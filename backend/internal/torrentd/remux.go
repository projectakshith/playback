package torrentd

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	ErrFFmpegMissing = errors.New("ffmpeg is not installed")
	ErrRemuxTimeout  = errors.New("remux did not produce a playable stream")
	remuxFilePattern = regexp.MustCompile(`^(master\.m3u8|init\.mp4|seg_[0-9]{6}\.m4s)$`)
)

// RemuxInfo describes a running ffmpeg HLS remux session.
type RemuxInfo struct {
	ID        string `json:"id"`
	TorrentID string `json:"torrentId"`
	FileIdx   int    `json:"fileIdx"`
	URL       string `json:"url"`
}

type remuxSession struct {
	info      RemuxInfo
	dir       string
	cmd       *exec.Cmd
	done      chan struct{}
	startedAt time.Time
}

type remuxManager struct {
	engine  Engine
	cfg     Config
	logger  *slog.Logger
	baseURL string

	mu       sync.Mutex
	sessions map[string]*remuxSession
	closed   bool
}

func newRemuxManager(engine Engine, cfg Config, logger *slog.Logger) *remuxManager {
	if logger == nil {
		logger = slog.Default()
	}
	return &remuxManager{
		engine:   engine,
		cfg:      cfg,
		logger:   logger,
		baseURL:  "http://" + cfg.Addr,
		sessions: make(map[string]*remuxSession),
	}
}

func (m *remuxManager) Start(ctx context.Context, torrentID string, fileIdx *int, hevc bool) (RemuxInfo, error) {
	torrent, err := m.engine.Get(torrentID)
	if err != nil {
		return RemuxInfo{}, err
	}
	if fileIdx == nil {
		idx := torrent.SelectedFile
		fileIdx = &idx
	}
	file, err := m.engine.File(torrentID, fileIdx)
	if err != nil {
		return RemuxInfo{}, err
	}
	if !file.IsVideo || file.Length <= 0 {
		return RemuxInfo{}, ErrInvalid
	}

	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		return RemuxInfo{}, ErrFFmpegMissing
	}

	var randomID [12]byte
	if _, err := rand.Read(randomID[:]); err != nil {
		return RemuxInfo{}, ErrUnavailable
	}
	id := hex.EncodeToString(randomID[:])
	baseDir := m.cfg.DataDir
	if baseDir == "" {
		baseDir = filepath.Join(os.TempDir(), "playback-torrentd")
	}
	dir := filepath.Join(baseDir, "remux", id)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return RemuxInfo{}, ErrUnavailable
	}

	streamURL := m.baseURL + "/stream/" + url.PathEscape(torrentID) + "/" + strconv.Itoa(file.Index)
	if m.cfg.Token != "" {
		streamURL += "?token=" + url.QueryEscape(m.cfg.Token)
	}
	playlistPath := filepath.Join(dir, "master.m3u8")
	args := []string{
		"-hide_banner", "-loglevel", "error", "-nostdin", "-y",
		"-reconnect", "1", "-reconnect_streamed", "1", "-reconnect_delay_max", "2",
		"-i", streamURL,
		"-map", "0:v:0", "-map", "0:a:0?", "-sn", "-dn",
		"-c:v", "copy",
	}
	if hevc {
		args = append(args, "-tag:v", "hvc1")
	}
	args = append(args,
		"-c:a", "aac", "-b:a", "640k", "-ac", "6",
		"-f", "hls", "-hls_time", "4", "-hls_playlist_type", "event", "-hls_list_size", "0",
		"-hls_segment_type", "fmp4", "-hls_flags", "independent_segments+split_by_time",
		"-hls_fmp4_init_filename", "init.mp4",
		"-hls_segment_filename", filepath.Join(dir, "seg_%06d.m4s"),
		playlistPath,
	)
	logFile, logErr := os.OpenFile(filepath.Join(dir, "ffmpeg.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if logErr != nil {
		_ = os.RemoveAll(dir)
		return RemuxInfo{}, ErrUnavailable
	}

	cmd := exec.Command(ffmpegPath, args...)
	cmd.Dir = dir
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		_ = os.RemoveAll(dir)
		if errors.Is(err, exec.ErrNotFound) {
			return RemuxInfo{}, ErrFFmpegMissing
		}
		return RemuxInfo{}, ErrUnavailable
	}

	session := &remuxSession{
		info: RemuxInfo{
			ID:        id,
			TorrentID: torrentID,
			FileIdx:   file.Index,
			URL:       m.remuxURL(id, "master.m3u8", m.cfg.Token),
		},
		dir:       dir,
		cmd:       cmd,
		done:      make(chan struct{}),
		startedAt: time.Now(),
	}
	go func() {
		_ = cmd.Wait()
		_ = logFile.Close()
		close(session.done)
	}()

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		_ = cmd.Process.Kill()
		<-session.done
		_ = os.RemoveAll(dir)
		return RemuxInfo{}, ErrUnavailable
	}
	m.sessions[id] = session
	m.mu.Unlock()

	ready, err := m.waitReady(ctx, session, playlistPath)
	if err != nil {
		m.Stop(id)
		return RemuxInfo{}, err
	}
	_ = ready
	return session.info, nil
}

func (m *remuxManager) remuxURL(id, file, token string) string {
	raw := m.baseURL + "/remux/" + id + "/" + file
	if token != "" {
		raw += "?token=" + url.QueryEscape(token)
	}
	return raw
}

func (m *remuxManager) waitReady(ctx context.Context, session *remuxSession, playlistPath string) (bool, error) {
	timer := time.NewTimer(20 * time.Second)
	defer timer.Stop()
	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()
	for {
		if ready, _ := remuxReady(session.dir, playlistPath); ready {
			return true, nil
		}
		select {
		case <-session.done:
			// One last check in case ffmpeg produced output and exited on a
			// short/complete input.
			if ready, _ := remuxReady(session.dir, playlistPath); ready {
				return true, nil
			}
			detail := ""
			if raw, err := os.ReadFile(filepath.Join(session.dir, "ffmpeg.log")); err == nil {
				text := strings.TrimSpace(string(raw))
				if len(text) > 400 {
					text = text[len(text)-400:]
				}
				detail = text
			}
			m.logger.Warn("remux ffmpeg exited before producing a playlist", "detail", detail)
			return false, ErrRemuxTimeout
		case <-ctx.Done():
			return false, ctx.Err()
		case <-timer.C:
			return false, ErrRemuxTimeout
		case <-ticker.C:
		}
	}
}

func remuxReady(dir, playlistPath string) (bool, error) {
	if _, err := os.Stat(filepath.Join(dir, "init.mp4")); err != nil {
		return false, nil
	}
	raw, err := os.ReadFile(playlistPath)
	if err != nil {
		return false, nil
	}
	text := string(raw)
	if !strings.Contains(text, "seg_000000.m4s") {
		return false, nil
	}
	segs, _ := filepath.Glob(filepath.Join(dir, "seg_*.m4s"))
	if len(segs) == 0 {
		return false, nil
	}
	stat, err := os.Stat(segs[0])
	return err == nil && stat.Size() > 0, nil
}

// Stop kills one remux session and removes its temporary directory.
func (m *remuxManager) Stop(id string) {
	m.mu.Lock()
	session := m.sessions[id]
	delete(m.sessions, id)
	m.mu.Unlock()
	if session == nil {
		return
	}
	if session.cmd.Process != nil {
		_ = session.cmd.Process.Kill()
	}
	<-session.done
	_ = os.RemoveAll(session.dir)
}

// StopTorrent stops every remux session belonging to a torrent.
func (m *remuxManager) StopTorrent(torrentID string) {
	m.mu.Lock()
	ids := make([]string, 0)
	for id, session := range m.sessions {
		if session.info.TorrentID == torrentID {
			ids = append(ids, id)
		}
	}
	m.mu.Unlock()
	for _, id := range ids {
		m.Stop(id)
	}
}

func (m *remuxManager) Close() error {
	m.mu.Lock()
	m.closed = true
	ids := make([]string, 0, len(m.sessions))
	for id := range m.sessions {
		ids = append(ids, id)
	}
	m.mu.Unlock()
	for _, id := range ids {
		m.Stop(id)
	}
	return nil
}

func (m *remuxManager) Lookup(id string) *remuxSession {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sessions[id]
}

// ServeFile writes one generated playlist/segment. Only known generated file
// names are served; arbitrary paths are rejected.
func (m *remuxManager) ServeFile(w http.ResponseWriter, r *http.Request, sessionID, name string) {
	if !remuxFilePattern.MatchString(name) {
		http.NotFound(w, r)
		return
	}
	session := m.Lookup(sessionID)
	if session == nil {
		http.NotFound(w, r)
		return
	}
	path := filepath.Join(session.dir, name)
	if name == "master.m3u8" {
		raw, err := os.ReadFile(path)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		text := string(raw)
		if m.cfg.Token != "" {
			token := url.QueryEscape(m.cfg.Token)
			text = strings.ReplaceAll(text, `URI="init.mp4"`, `URI="init.mp4?token=`+token+`"`)
			lines := strings.Split(text, "\n")
			for i, line := range lines {
				trimmed := strings.TrimSpace(line)
				if trimmed == "" || strings.HasPrefix(trimmed, "#") {
					continue
				}
				if !strings.Contains(trimmed, "token=") {
					lines[i] = trimmed + "?token=" + token
				}
			}
			text = strings.Join(lines, "\n")
		}
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Accept-Ranges", "bytes")
		http.ServeContent(w, r, "master.m3u8", time.Time{}, strings.NewReader(text))
		return
	}
	switch {
	case name == "init.mp4" || name == "master.m3u8" || strings.HasPrefix(name, "seg_"):
		if strings.HasSuffix(name, ".m4s") {
			w.Header().Set("Content-Type", "video/mp4")
		} else if strings.HasSuffix(name, ".mp4") {
			w.Header().Set("Content-Type", "video/mp4")
		}
	}
	http.ServeFile(w, r, path)
}
