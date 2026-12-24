package torrentd

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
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
	ErrRemuxTimeout  = errors.New("remux did not start")
	remuxFilePattern = regexp.MustCompile(`^(master\.m3u8|init\.mp4|seg_[0-9]{6}\.m4s)$`)
)

// RemuxInfo describes a running ffmpeg HLS remux session.
type RemuxInfo struct {
	ID            string  `json:"id"`
	TorrentID     string  `json:"torrentId"`
	FileIdx       int     `json:"fileIdx"`
	URL           string  `json:"url"`
	StartSeconds  float64 `json:"startSeconds"`
	RetainedStart float64 `json:"retainedStart"`
	GeneratedEnd  float64 `json:"generatedEnd"`
	Finished      bool    `json:"finished"`
	Bytes         int64   `json:"bytes"`
}

type remuxSession struct {
	info       RemuxInfo
	dir        string
	cmd        *exec.Cmd
	stderr     *tailBuffer
	done       chan struct{}
	startedAt  time.Time
	lastAccess time.Time
}

// tailBuffer keeps only the last few KiB of a process's stderr so errors stay
// diagnosable without growing an unbounded log file during long playback.
type tailBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

const tailBufferLimit = 4096

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, _ = b.buf.Write(p)
	if b.buf.Len() > tailBufferLimit {
		data := b.buf.Bytes()
		trimmed := append([]byte(nil), data[len(data)-tailBufferLimit:]...)
		b.buf.Reset()
		_, _ = b.buf.Write(trimmed)
	}
	return len(p), nil
}

func (b *tailBuffer) summary(maxLines int) string {
	if b == nil {
		return ""
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	raw := strings.TrimSpace(b.buf.String())
	if raw == "" {
		return ""
	}
	lines := strings.Split(raw, "\n")
	kept := make([]string, 0, maxLines)
	for i := len(lines) - 1; i >= 0 && len(kept) < maxLines; i-- {
		if line := strings.TrimSpace(lines[i]); line != "" {
			kept = append([]string{line}, kept...)
		}
	}
	summary := strings.Join(kept, " | ")
	if len(summary) > 240 {
		summary = summary[len(summary)-240:]
	}
	return summary
}

type remuxManager struct {
	engine  Engine
	cfg     Config
	logger  *slog.Logger
	baseURL string

	mu            sync.Mutex
	sessions      map[string]*remuxSession
	closed        bool
	janitorCancel context.CancelFunc
	janitorDone   chan struct{}
}

func newRemuxManager(engine Engine, cfg Config, logger *slog.Logger) *remuxManager {
	if logger == nil {
		logger = slog.Default()
	}
	m := &remuxManager{
		engine:   engine,
		cfg:      cfg,
		logger:   logger,
		baseURL:  "http://" + cfg.Addr,
		sessions: make(map[string]*remuxSession),
	}
	if cfg.DataDir != "" {
		m.cleanupOrphans()
	}
	return m
}

func (m *remuxManager) Start(ctx context.Context, torrentID string, fileIdx *int, hevc bool, startSeconds float64) (RemuxInfo, error) {
	if startSeconds < 0 || math.IsNaN(startSeconds) || math.IsInf(startSeconds, 0) {
		return RemuxInfo{}, ErrInvalid
	}
	m.mu.Lock()
	busy := m.closed || len(m.sessions) >= 2
	m.mu.Unlock()
	if busy {
		return RemuxInfo{}, ErrBusy
	}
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
		"-re",
	}
	if startSeconds > 0 {
		args = append(args, "-ss", strconv.FormatFloat(startSeconds, 'f', 3, 64))
	}
	args = append(args, "-i", streamURL,
		"-map", "0:v:0", "-map", "0:a:0?", "-sn", "-dn",
		"-c:v", "copy", "-avoid_negative_ts", "make_zero",
	)
	if hevc {
		args = append(args, "-tag:v", "hvc1")
	}
	args = append(args,
		"-c:a", "aac", "-b:a", "640k", "-ac", "6",
		// 2 s segments halve time-to-first-frame for this realtime-paced
		// (-re) remux, so startup and seek restarts become playable sooner.
		"-f", "hls", "-hls_time", "2", "-hls_playlist_type", "event", "-hls_list_size", "0",
		"-hls_segment_type", "fmp4", "-hls_flags", "independent_segments+split_by_time+temp_file",
		"-hls_fmp4_init_filename", "init.mp4",
		"-hls_segment_filename", filepath.Join(dir, "seg_%06d.m4s"),
		playlistPath,
	)
	// The process is paced at playback speed and its diagnostics are kept in a
	// small tail buffer instead of an unbounded log file. Session readiness is
	// checked from HLS output.
	stderr := &tailBuffer{}
	cmd := exec.Command(ffmpegPath, args...)
	cmd.Dir = dir
	cmd.Stdout = io.Discard
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		_ = os.RemoveAll(dir)
		if errors.Is(err, exec.ErrNotFound) {
			return RemuxInfo{}, ErrFFmpegMissing
		}
		return RemuxInfo{}, ErrUnavailable
	}

	session := &remuxSession{
		info: RemuxInfo{
			ID:           id,
			TorrentID:    torrentID,
			FileIdx:      file.Index,
			URL:          m.remuxURL(id, "master.m3u8", m.cfg.Token),
			StartSeconds: startSeconds,
		},
		dir:        dir,
		cmd:        cmd,
		stderr:     stderr,
		done:       make(chan struct{}),
		startedAt:  time.Now(),
		lastAccess: time.Now(),
	}
	go func() {
		_ = cmd.Wait()
		close(session.done)
	}()

	m.mu.Lock()
	if m.closed || len(m.sessions) >= 2 {
		m.mu.Unlock()
		_ = cmd.Process.Kill()
		<-session.done
		_ = os.RemoveAll(dir)
		return RemuxInfo{}, ErrUnavailable
	}
	m.sessions[id] = session
	m.startJanitorLocked()
	m.mu.Unlock()

	ready, err := m.waitReady(ctx, session, playlistPath)
	if err != nil {
		m.logger.Warn("remux start failed", "session", id, "torrent", torrentID, "error", err)
		m.Stop(id)
		return RemuxInfo{}, err
	}
	_ = ready
	return m.Status(id)
}

func (m *remuxManager) remuxURL(id, file, token string) string {
	raw := m.baseURL + "/remux/" + id + "/" + file
	if token != "" {
		raw += "?token=" + url.QueryEscape(token)
	}
	return raw
}

const remuxStartTimeout = 45 * time.Second

func (m *remuxManager) torrentSnapshot(torrentID string) string {
	torrent, err := m.engine.Get(torrentID)
	if err != nil {
		return ""
	}
	status := torrent.Status
	parts := []string{fmt.Sprintf("%.1f MB downloaded", float64(status.BytesCompleted)/(1<<20))}
	if status.DownloadRate > 0 {
		parts = append(parts, fmt.Sprintf("%.2f MB/s", float64(status.DownloadRate)/(1<<20)))
	}
	if status.Peers > 0 {
		parts = append(parts, fmt.Sprintf("%d peers", status.Peers))
	} else {
		parts = append(parts, "no peers")
	}
	return strings.Join(parts, ", ")
}

func (m *remuxManager) waitReady(ctx context.Context, session *remuxSession, playlistPath string) (bool, error) {
	timer := time.NewTimer(remuxStartTimeout)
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
			if detail := session.stderr.summary(3); detail != "" {
				return false, fmt.Errorf("%w: ffmpeg exited before producing a segment (%s)", ErrRemuxTimeout, detail)
			}
			if snapshot := m.torrentSnapshot(session.info.TorrentID); snapshot != "" {
				return false, fmt.Errorf("%w: ffmpeg exited before receiving torrent data (%s)", ErrRemuxTimeout, snapshot)
			}
			return false, fmt.Errorf("%w: ffmpeg exited before producing a segment", ErrRemuxTimeout)
		case <-ctx.Done():
			return false, ctx.Err()
		case <-timer.C:
			detail := fmt.Sprintf("timed out after %s waiting for the first 2s segment", remuxStartTimeout)
			if snapshot := m.torrentSnapshot(session.info.TorrentID); snapshot != "" {
				detail += " (" + snapshot + ")"
			}
			if ffmpegDetail := session.stderr.summary(1); ffmpegDetail != "" {
				detail += " [ffmpeg: " + ffmpegDetail + "]"
			}
			return false, fmt.Errorf("%w: %s", ErrRemuxTimeout, detail)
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
	if m.janitorCancel != nil {
		m.janitorCancel()
	}
	done := m.janitorDone
	ids := make([]string, 0, len(m.sessions))
	for id := range m.sessions {
		ids = append(ids, id)
	}
	m.mu.Unlock()
	if done != nil {
		<-done
	}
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
	m.mu.Lock()
	session := m.sessions[sessionID]
	if session != nil {
		session.lastAccess = time.Now()
	}
	m.mu.Unlock()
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
