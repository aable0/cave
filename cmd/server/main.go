// Command server runs the Cave HTTP API and serves the embedded web UI.
package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	webui "cave/frontend"
	"cave/internal/auth"
	"cave/internal/config"
	"cave/internal/db"
	"cave/internal/handlers"
	"cave/internal/storage"
)

func main() {
	// `cave healthcheck` is the container's health probe. It comes before
	// run() so it works without the server's required environment.
	if len(os.Args) > 1 && os.Args[1] == healthcheckCommand {
		if err := healthcheck(); err != nil {
			fmt.Fprintln(os.Stderr, "cave healthcheck:", err)
			os.Exit(1)
		}
		return
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "cave:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	store, err := storage.New(cfg.DataDir)
	if err != nil {
		return fmt.Errorf("prepare data directory: %w", err)
	}
	database, err := db.Open(ctx, filepath.Join(cfg.DataDir, "demovault.db"))
	if err != nil {
		return err
	}
	defer database.Close()

	srv := &handlers.Server{
		Cfg:   cfg,
		DB:    database,
		Store: store,
		Auth:  auth.New(cfg.AppPassword, cfg.SessionSecret, cfg.CookieSecure, time.Now),
		Now:   time.Now,
		Log:   logger,
	}

	// The React build is embedded in the binary. A binary built
	// before `make build-frontend` still serves the API.
	ui := webui.Dist()
	if _, err := fs.Stat(ui, "index.html"); err != nil {
		logger.Warn("web UI is not embedded in this binary; run `make build-frontend` and rebuild, or use `make dev-frontend`")
	}

	httpServer := &http.Server{
		Addr:    ":" + strconv.Itoa(cfg.Port),
		Handler: srv.Handler(handlers.SPA(ui)),
		// Only the header read is bounded: ReadTimeout/WriteTimeout would
		// cut off 100MB uploads and long audio streams on slow links.
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	serveErr := make(chan error, 1)
	go func() { serveErr <- httpServer.ListenAndServe() }()
	logger.Info("cave listening", "addr", httpServer.Addr, "data_dir", cfg.DataDir,
		"max_upload_mb", cfg.MaxUploadMB, "cookie_secure", cfg.CookieSecure)

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
	}

	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return nil
}
