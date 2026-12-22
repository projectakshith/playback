package torrentd

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/storage"
)

const (
	metadataTimeout = 30 * time.Second
	headerBytes     = 4 * MiB
	maxSessions     = 16
	maxReaders      = 32
)

type Manager struct {
	mu          sync.Mutex
	cfg         Config
	logger      *slog.Logger
	cacheDir    string
	client      *torrent.Client
	storage     storage.ClientImplCloser
	cache       *pieceCache
	sessions    map[string]*session
	byTorrent   map[*torrent.Torrent]*session
	ctx         context.Context
	cancel      context.CancelFunc
	wg          sync.WaitGroup
	readerSlots chan struct{}
	closed      bool
	closeOnce   sync.Once
	closeErr    error
}

// All session fields are protected by Manager.mu. Each streaming reader owns
// its position and cancellation context independently.
type session struct {
	id, title                string
	t                        *torrent.Torrent
	ctx                      context.Context
	cancel                   context.CancelFunc
	readCtx                  context.Context
	cancelReads              context.CancelFunc
	ready                    chan struct{}
	waiters                  int
	err                      error
	files                    []*torrent.File
	fileInfo                 []FileInfo
	selected                 int
	priorities               map[int]struct{}
	residentPieces           map[string]int64
	lastSample               time.Time
	lastDown, lastUp         int64
	downloadRate, uploadRate int64
	uploadStopped            bool
}

func NewManager(cfg Config, logger *slog.Logger) (*Manager, error) {
	return newManager(cfg, logger, nil)
}

// customize is used by offline tests to disable every network transport.
func newManager(cfg Config, logger *slog.Logger, customize func(*torrent.ClientConfig)) (*Manager, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if logger == nil {
		logger = slog.Default()
	}
	cacheDir := filepath.Join(cfg.DataDir, "torrents")
	if err := os.MkdirAll(cacheDir, 0700); err != nil {
		return nil, fmt.Errorf("create cache: %w", err)
	}
	// All active and inactive torrent pieces share one hard LRU budget.
	disk, err := newPieceCache(cacheDir, cfg.PieceCacheBytes())
	if err != nil {
		return nil, fmt.Errorf("initialize piece cache: %w", err)
	}

	clientCfg := torrent.NewDefaultClientConfig()
	clientCfg.DataDir = cacheDir
	clientCfg.DefaultStorage = disk
	clientCfg.ListenPort = cfg.ListenPort
	clientCfg.NoDefaultPortForwarding = true
	clientCfg.NoDHT = cfg.DisableDHT
	clientCfg.Seed = cfg.Seed
	clientCfg.EstablishedConnsPerTorrent = cfg.MaxConnections
	clientCfg.HalfOpenConnsPerTorrent = min(25, cfg.MaxConnections)
	clientCfg.TotalHalfOpenConns = cfg.MaxConnections
	clientCfg.MaxUnverifiedBytes = min(32*MiB, cfg.PieceCacheBytes()/4)
	clientCfg.MaxPendingIncomingHandshakes = cfg.MaxConnections
	// Keep application logs independent of the contents of magnet/tracker URLs.
	clientCfg.Slogger = slog.New(slog.NewTextHandler(io.Discard, nil))
	if customize != nil {
		customize(clientCfg)
	}
	client, err := torrent.NewClient(clientCfg)
	if err != nil {
		_ = disk.Close()
		return nil, fmt.Errorf("create torrent client: %w", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	m := &Manager{
		cfg: cfg, logger: logger, cacheDir: cacheDir, client: client, storage: disk, cache: disk,
		sessions: make(map[string]*session), byTorrent: make(map[*torrent.Torrent]*session),
		ctx: ctx, cancel: cancel, readerSlots: make(chan struct{}, maxReaders),
	}
	m.wg.Add(1)
	go m.sampleLoop()
	return m, nil
}

func (m *Manager) Open(ctx context.Context, req OpenRequest) (TorrentInfo, error) {
	spec, err := requestSpec(req)
	if err != nil {
		return TorrentInfo{}, err
	}
	return m.openSpec(ctx, req, spec)
}

func (m *Manager) openSpec(ctx context.Context, req OpenRequest, spec *torrent.TorrentSpec) (TorrentInfo, error) {
	if err := ctx.Err(); err != nil {
		return TorrentInfo{}, err
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return TorrentInfo{}, ErrUnavailable
	}
	// Allow already-open torrents to be returned even when the session limit is reached.
	// Creating a new library torrent is cheap until its metadata/storage is opened.
	t, newTorrent, err := m.client.AddTorrentSpec(spec)
	if err != nil {
		m.mu.Unlock()
		return TorrentInfo{}, ErrUnavailable
	}
	s := m.byTorrent[t]
	if s == nil {
		if len(m.sessions) >= min(maxSessions, m.cfg.MaxConnections) {
			if newTorrent {
				t.Drop()
			}
			m.mu.Unlock()
			return TorrentInfo{}, ErrBusy
		}
		var randomID [12]byte
		if _, err := rand.Read(randomID[:]); err != nil {
			t.Drop()
			m.mu.Unlock()
			return TorrentInfo{}, ErrUnavailable
		}
		sessionCtx, cancel := context.WithCancel(m.ctx)
		readCtx, cancelReads := context.WithCancel(sessionCtx)
		s = &session{id: hex.EncodeToString(randomID[:]), title: req.Title, t: t, ctx: sessionCtx, cancel: cancel,
			readCtx: readCtx, cancelReads: cancelReads, ready: make(chan struct{}), selected: -1,
			priorities: make(map[int]struct{}), lastSample: time.Now()}
		m.sessions[s.id] = s
		m.byTorrent[t] = s
		m.rebalanceLocked()
		m.wg.Add(1)
		go m.loadMetadata(s, req.FileIdx)
	}
	s.waiters++
	m.mu.Unlock()
	defer m.releaseOpen(s)

	select {
	case <-ctx.Done():
		return TorrentInfo{}, ctx.Err()
	case <-s.ctx.Done():
		// When metadata failed, the error was published before cancellation.
		select {
		case <-s.ready:
			if s.err != nil {
				return TorrentInfo{}, s.err
			}
		default:
			return TorrentInfo{}, ErrNotFound
		}
	case <-s.ready:
		if s.err != nil {
			return TorrentInfo{}, s.err
		}
	}
	if req.FileIdx != nil {
		return m.Select(s.id, *req.FileIdx)
	}
	return m.Get(s.id)
}

func (m *Manager) releaseOpen(s *session) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s.waiters--
	if s.waiters == 0 && s.selected < 0 && m.sessions[s.id] == s {
		m.dropLocked(s)
	}
}

func (m *Manager) loadMetadata(s *session, requested *int) {
	defer m.wg.Done()
	ctx, cancel := context.WithTimeout(s.ctx, metadataTimeout)
	defer cancel()
	var err error
	select {
	case <-s.t.GotInfo():
	case <-s.t.Closed():
		err = ErrUnavailable
	case <-ctx.Done():
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			err = ErrMetadataTimeout
		} else {
			err = ErrUnavailable
		}
	}
	var files []*torrent.File
	var infos []FileInfo
	selected := -1
	if err == nil {
		files = s.t.Files()
		infos = make([]FileInfo, len(files))
		for i, f := range files {
			name := f.DisplayPath()
			infos[i] = FileInfo{Index: i, Name: name, Length: f.Length(), IsVideo: IsVideo(name)}
		}
		selected, err = SelectVideo(infos, requested)
		if err != nil {
			err = fmt.Errorf("%w: no selected video file", ErrInvalid)
		}
	}
	if err == nil && (s.t.Info().PieceLength <= 0 || s.t.Info().PieceLength > m.cfg.PieceCacheBytes()/2) {
		err = fmt.Errorf("%w: piece size exceeds the cache capacity", ErrInvalid)
	}
	if err == nil {
		// No piece data is requested before metadata and file selection succeed.
		if openErr := s.t.OpenStorage(ctx, nil); openErr != nil {
			err = ErrUnavailable
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.sessions[s.id] != s {
		s.err = ErrNotFound
		close(s.ready)
		return
	}
	if err != nil {
		s.err = err
		close(s.ready)
		m.dropLocked(s)
		return
	}
	s.files, s.fileInfo = files, infos
	for _, f := range files {
		f.SetPriority(torrent.PiecePriorityNone)
	}
	m.selectLocked(s, selected)
	close(s.ready)
	m.logger.Info("torrent session opened", "id", s.id, "files", len(files))
}

func (m *Manager) rebalanceLocked() {
	if len(m.sessions) == 0 {
		return
	}
	budget := max(1, m.cfg.MaxConnections/len(m.sessions))
	for _, s := range m.sessions {
		s.t.SetMaxEstablishedConns(budget)
	}
}

func (m *Manager) Delete(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.sessions[id]
	if s == nil {
		return ErrNotFound
	}
	m.dropLocked(s)
	m.cache.TrimToCapacity()
	m.logger.Info("torrent session dropped", "id", id)
	return nil
}

func (m *Manager) dropLocked(s *session) {
	delete(m.sessions, s.id)
	delete(m.byTorrent, s.t)
	s.cancel()
	s.t.Drop()
	m.rebalanceLocked()
}

func (m *Manager) Close() error {
	m.closeOnce.Do(func() {
		m.mu.Lock()
		m.closed = true
		m.cancel()
		for _, s := range m.sessions {
			m.dropLocked(s)
		}
		m.mu.Unlock()
		m.wg.Wait()
		m.cache.TrimToCapacity()
		m.closeErr = errors.Join(append(m.client.Close(), m.storage.Close())...)
	})
	return m.closeErr
}
