package torrentd

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const maxRequestBytes = 64 << 10

type api struct {
	engine  Engine
	logger  *slog.Logger
	origins map[string]bool
	token   string
	remux   *remuxManager
}

// Handler wraps the API router and owns background remux sessions.
type Handler struct {
	next  http.Handler
	remux *remuxManager
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.next.ServeHTTP(w, r)
}

func (h *Handler) Close() error {
	return h.remux.Close()
}

func NewHandler(engine Engine, cfg Config, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	a := &api{engine: engine, logger: logger, token: cfg.Token, origins: make(map[string]bool)}
	a.remux = newRemuxManager(engine, cfg, logger)
	for _, origin := range cfg.AllowedOrigins {
		a.origins[origin] = true
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", a.health)
	mux.HandleFunc("POST /open", a.open)
	mux.HandleFunc("GET /torrents", a.list)
	mux.HandleFunc("GET /torrents/{id}", a.get)
	mux.HandleFunc("POST /torrents/{id}/select", a.selectFile)
	mux.HandleFunc("DELETE /torrents/{id}", a.delete)
	mux.HandleFunc("GET /torrents/{id}/stream", a.stream)
	mux.HandleFunc("GET /stream/{id}/{fileIdx}", a.stream)
	mux.HandleFunc("POST /remux", a.remuxCreate)
	mux.HandleFunc("GET /remux/{session}/status", a.remuxStatus)
	mux.HandleFunc("GET /remux/{session}/{file...}", a.remuxFile)
	mux.HandleFunc("DELETE /remux/{session}", a.remuxDelete)
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Origin")
		w.Header().Set("Cache-Control", "no-store")
		if origin := r.Header.Get("Origin"); origin != "" {
			if !a.origins[origin] {
				respondError(w, http.StatusForbidden, "origin is not allowed")
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, POST, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Range, Authorization, X-Torrentd-Token")
			w.Header().Set("Access-Control-Expose-Headers", "Content-Range, Accept-Ranges, Content-Length")
		}
		if r.Header.Get("Access-Control-Request-Private-Network") == "true" {
			w.Header().Set("Access-Control-Allow-Private-Network", "true")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.URL.Path != "/health" && !a.authorized(r) {
			respondError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		if _, pattern := mux.Handler(r); pattern == "" {
			respondError(w, http.StatusNotFound, "endpoint not found")
			return
		}
		mux.ServeHTTP(w, r)
	})
	return &Handler{next: next, remux: a.remux}
}

func (a *api) authorized(r *http.Request) bool {
	if a.token == "" {
		return true
	}
	match := func(s string) bool { return subtle.ConstantTimeCompare([]byte(s), []byte(a.token)) == 1 }
	if match(r.Header.Get("X-Torrentd-Token")) {
		return true
	}
	scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if ok && strings.EqualFold(scheme, "Bearer") && match(token) {
		return true
	}
	// Media players and ffmpeg cannot always set custom headers; accept the
	// same token as a query parameter for local stream/remux requests.
	return match(r.URL.Query().Get("token"))
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(target); err != nil {
		invalidJSON(w, err)
		return false
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		invalidJSON(w, err)
		return false
	}
	return true
}

func invalidJSON(w http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		respondError(w, http.StatusRequestEntityTooLarge, "request body is too large")
		return
	}
	respondError(w, http.StatusBadRequest, "invalid JSON request")
}

func respond(w http.ResponseWriter, status int, fields map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(fields)
}
func respondError(w http.ResponseWriter, status int, message string) {
	respond(w, status, map[string]any{"ok": false, "error": message})
}
func respondTorrent(w http.ResponseWriter, t TorrentInfo) {
	respond(w, http.StatusOK, map[string]any{"ok": true, "torrent": t})
}

func (a *api) failure(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalid):
		respondError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, ErrNotFound):
		respondError(w, http.StatusNotFound, "torrent or file not found")
	case errors.Is(err, ErrConflict):
		respondError(w, http.StatusConflict, "file is not selected or metadata is pending")
	case errors.Is(err, ErrMetadataTimeout):
		respondError(w, http.StatusGatewayTimeout, "metadata timed out")
	case errors.Is(err, ErrBusy):
		respondError(w, http.StatusServiceUnavailable, "daemon is busy")
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		respondError(w, http.StatusRequestTimeout, "request canceled")
	case errors.Is(err, ErrRange):
		respondError(w, http.StatusRequestedRangeNotSatisfiable, "invalid byte range")
	default:
		a.logger.Warn("torrent operation failed")
		respondError(w, http.StatusServiceUnavailable, "torrent is unavailable")
	}
}

func (a *api) health(w http.ResponseWriter, _ *http.Request) {
	respond(w, http.StatusOK, map[string]any{"ok": true, "version": Version, "interface": "", "vpnBound": false, "activeTorrents": len(a.engine.List())})
}
func (a *api) open(w http.ResponseWriter, r *http.Request) {
	var req OpenRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Magnet == "" && req.InfoHash == "" {
		respondError(w, http.StatusBadRequest, "magnet or infohash is required")
		return
	}
	t, err := a.engine.Open(r.Context(), req)
	if err != nil {
		a.failure(w, err)
		return
	}
	respondTorrent(w, t)
}
func (a *api) list(w http.ResponseWriter, _ *http.Request) {
	torrents := a.engine.List()
	if torrents == nil {
		torrents = []TorrentInfo{}
	}
	respond(w, http.StatusOK, map[string]any{"ok": true, "torrents": torrents})
}
func (a *api) get(w http.ResponseWriter, r *http.Request) {
	t, err := a.engine.Get(r.PathValue("id"))
	if err != nil {
		a.failure(w, err)
		return
	}
	respondTorrent(w, t)
}
func (a *api) selectFile(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FileIdx *int `json:"fileIdx"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.FileIdx == nil || *req.FileIdx < 0 {
		respondError(w, http.StatusBadRequest, "fileIdx is required")
		return
	}
	t, err := a.engine.Select(r.PathValue("id"), *req.FileIdx)
	if err != nil {
		a.failure(w, err)
		return
	}
	respondTorrent(w, t)
}
func (a *api) delete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := a.engine.Delete(id); err != nil {
		a.failure(w, err)
		return
	}
	a.remux.StopTorrent(id)
	respond(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *api) remuxCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TorrentID    string  `json:"torrentId"`
		FileIdx      *int    `json:"fileIdx"`
		HEVC         bool    `json:"hevc"`
		StartSeconds float64 `json:"startSeconds"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.TorrentID) == "" {
		respondError(w, http.StatusBadRequest, "torrentId is required")
		return
	}
	info, err := a.remux.Start(r.Context(), req.TorrentID, req.FileIdx, req.HEVC, req.StartSeconds)
	if err != nil {
		switch {
		case errors.Is(err, ErrFFmpegMissing):
			respondError(w, http.StatusServiceUnavailable, "ffmpeg is not installed or not on PATH")
		case errors.Is(err, ErrRemuxTimeout):
			respondError(w, http.StatusGatewayTimeout, "ffmpeg did not produce a playable stream")
		default:
			a.failure(w, err)
		}
		return
	}
	respond(w, http.StatusOK, map[string]any{"ok": true, "remux": info})
}

func (a *api) remuxStatus(w http.ResponseWriter, r *http.Request) {
	info, err := a.remux.Status(r.PathValue("session"))
	if err != nil {
		a.failure(w, err)
		return
	}
	respond(w, http.StatusOK, map[string]any{"ok": true, "remux": info})
}

func (a *api) remuxFile(w http.ResponseWriter, r *http.Request) {
	a.remux.ServeFile(w, r, r.PathValue("session"), r.PathValue("file"))
}

func (a *api) remuxDelete(w http.ResponseWriter, r *http.Request) {
	a.remux.Stop(r.PathValue("session"))
	respond(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *api) stream(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var index *int
	if raw := r.PathValue("fileIdx"); raw != "" {
		i, err := strconv.Atoi(raw)
		if err != nil || i < 0 {
			respondError(w, http.StatusBadRequest, "invalid file index")
			return
		}
		index = &i
	}
	file, err := a.engine.File(id, index)
	if err != nil {
		a.failure(w, err)
		return
	}
	w.Header().Set("Accept-Ranges", "bytes")
	if len(r.Header.Values("Range")) > 1 {
		w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", file.Length))
		a.failure(w, ErrRange)
		return
	}
	br, err := ParseRange(r.Header.Get("Range"), file.Length)
	if err != nil {
		w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", file.Length))
		a.failure(w, err)
		return
	}
	var reader io.ReadCloser
	if r.Method != http.MethodHead && br.Length > 0 {
		reader, err = a.engine.Reader(r.Context(), id, file.Index, br.Start, br.Length)
		if err != nil {
			a.failure(w, err)
			return
		}
		defer reader.Close()
	}
	w.Header().Set("Content-Type", VideoMIME(file.Name))
	w.Header().Set("Content-Length", strconv.FormatInt(br.Length, 10))
	status := http.StatusOK
	if br.Partial {
		status = http.StatusPartialContent
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", br.Start, br.Start+br.Length-1, file.Length))
	}
	w.WriteHeader(status)
	if reader == nil {
		return
	}
	// Flush the Range headers immediately, then copy at most the requested bytes
	// with a fixed buffer. Apply a per-write deadline, not a whole-movie timeout.
	controller := http.NewResponseController(w)
	_ = controller.Flush()
	dst := &streamWriter{w: w, controller: controller}
	if n, err := io.CopyBuffer(dst, io.LimitReader(reader, br.Length), make([]byte, 64<<10)); err != nil || n != br.Length {
		if r.Context().Err() == nil {
			a.logger.Info("stream ended before requested range completed", "bytes", n)
		}
	}
}

type streamWriter struct {
	w          http.ResponseWriter
	controller *http.ResponseController
}

func (s *streamWriter) Write(p []byte) (int, error) {
	_ = s.controller.SetWriteDeadline(time.Now().Add(30 * time.Second))
	n, err := s.w.Write(p)
	if err == nil {
		err = s.controller.Flush()
		if errors.Is(err, http.ErrNotSupported) {
			err = nil
		}
	}
	return n, err
}
