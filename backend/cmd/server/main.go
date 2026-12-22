package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/playback/backend/internal/config"
	"github.com/playback/backend/internal/httpapi"
)

func main() {
	cfg := config.Load()
	server := httpapi.NewServer(cfg)
	server.WarmSports()

	httpServer := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           server.Router(),
		ReadHeaderTimeout: 5 * time.Second,
		// Media playback (including progressive MP4 ranges) is relayed through
		// the stream proxy, so there is no short global write deadline.
		WriteTimeout: 0,
		IdleTimeout:  60 * time.Second,
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		source := "local seed"
		if cfg.HasTMDB() {
			source = "tmdb"
		}
		slog.Info("playback backend listening",
			"addr", "http://localhost:"+cfg.Port,
			"source", source,
			"proxyImages", cfg.ProxyImages,
		)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server stopped unexpectedly", "error", err)
			os.Exit(1)
		}
	}()

	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
	slog.Info("playback backend shut down cleanly")
}
