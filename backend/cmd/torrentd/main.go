package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/playback/backend/internal/torrentd"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(logger); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		logger.Error("torrentd stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := torrentd.ParseConfig(os.Args[1:], os.Getenv, os.Stderr)
	if err != nil {
		return err
	}
	requestedCacheBytes := cfg.CacheBytes
	if err := cfg.LimitCacheToDisk(); err != nil {
		return err
	}
	logger.Info("torrentd cache budget", "requestedBytes", requestedCacheBytes, "totalBytes", cfg.CacheBytes, "pieceBytes", cfg.PieceCacheBytes(), "remuxBytes", cfg.RemuxCacheBytes)
	listener, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return err
	}
	defer listener.Close()
	cfg.Addr = listener.Addr().String()
	manager, err := torrentd.NewManager(cfg, logger)
	if err != nil {
		return err
	}
	defer manager.Close()
	handler := torrentd.NewHandler(manager, cfg, logger)
	defer handler.Close()
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 << 10}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	serveErr := make(chan error, 1)
	go func() { serveErr <- server.Serve(listener) }()
	logger.Info("torrentd listening", "address", listener.Addr().String(), "version", torrentd.Version)
	select {
	case err := <-serveErr:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
		// Stop torrent readers first; long running Range requests can then exit.
		closeErr := manager.Close()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			_ = server.Close()
			return errors.Join(closeErr, err)
		}
		return closeErr
	}
}
