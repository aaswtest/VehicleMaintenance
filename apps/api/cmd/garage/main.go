// Command garage is the single binary behind the Garage Logbook backend.
//
// It runs in three modes — api, worker and migrate — which is what "modular
// monolith plus an async worker pool" means in practice (§04): one artefact to
// build, version and deploy, started twice with different arguments.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/alanmorrison/garage-logbook/apps/api/internal/attachments"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/config"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/db"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/server"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/worker"
)

// usageError is a mistake in how the command was invoked, rather than a failure
// while running it.
//
// It is printed plainly on stderr because routing a usage message through the
// structured logger renders its newlines as \n escapes and buries the text
// behind a timestamp and a level — close to unreadable for someone who has just
// mistyped a command and needs to see the argument list.
type usageError struct{ err error }

func (u usageError) Error() string { return u.err.Error() }
func (u usageError) Unwrap() error { return u.err }

func usageErrorf(format string, a ...any) error {
	return usageError{fmt.Errorf(format, a...)}
}

func main() {
	if err := run(); err != nil {
		var invocation usageError
		if errors.As(err, &invocation) {
			fmt.Fprintln(os.Stderr, invocation.Error())
			os.Exit(2)
		}
		slog.Error("fatal", "error", err)
		os.Exit(1)
	}
}

func usage() string {
	return strings.TrimSpace(`
garage — Garage Logbook backend

Usage:
  garage api                 Serve the HTTP API
  garage worker              Run the background job pool
  garage migrate [up|down|status|reset]
                             Apply database migrations (default: up)
  garage admin [list|grant|revoke]
                             Inspect and adjust accounts from the shell
`)
}

func run() error {
	mode := "api"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	setupLogging(cfg)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch mode {
	case "api":
		return runAPI(ctx, cfg)
	case "worker":
		return runWorker(ctx, cfg)
	case "migrate":
		direction := "up"
		if len(os.Args) > 2 {
			direction = os.Args[2]
		}
		return runMigrate(ctx, cfg, direction)
	case "admin":
		return runAdmin(ctx, cfg, os.Args[2:])
	case "-h", "--help", "help":
		fmt.Println(usage())
		return nil
	default:
		return usageErrorf("unknown mode %q\n\n%s", mode, usage())
	}
}

func runMigrate(ctx context.Context, cfg config.Config, direction string) error {
	if err := db.Migrate(ctx, cfg.Database.URL, direction); err != nil {
		return err
	}

	// River owns its own schema, so its migrations run alongside — but only in
	// the forward direction, where they are additive and safe.
	if direction == "up" {
		store, err := db.Open(ctx, cfg.Database)
		if err != nil {
			return err
		}
		defer store.Close()

		if err := worker.Migrate(ctx, store.Pool); err != nil {
			return err
		}
	}

	slog.Info("migrations complete", "direction", direction)
	return nil
}

func runAPI(ctx context.Context, cfg config.Config) error {
	store, err := db.Open(ctx, cfg.Database)
	if err != nil {
		return err
	}
	defer store.Close()

	handler, err := server.New(ctx, cfg, store)
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		slog.Info("api listening", "addr", cfg.HTTPAddr, "env", cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	select {
	case err := <-serverErr:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
		slog.Info("shutting down api")
	}

	// Give in-flight requests a chance to finish before dropping connections.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	return nil
}

func runWorker(ctx context.Context, cfg config.Config) error {
	store, err := db.Open(ctx, cfg.Database)
	if err != nil {
		return err
	}
	defer store.Close()

	objects, err := attachments.NewObjectStore(ctx, cfg.S3)
	if err != nil {
		return err
	}
	pool, err := worker.New(store, objects, 0)
	if err != nil {
		return err
	}
	if err := pool.Start(ctx); err != nil {
		return err
	}

	<-ctx.Done()
	slog.Info("shutting down worker")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return pool.Stop(shutdownCtx)
}

func setupLogging(cfg config.Config) {
	level := slog.LevelInfo
	switch strings.ToLower(cfg.LogLevel) {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	}

	var handler slog.Handler
	if cfg.Env == "development" {
		handler = slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level})
	} else {
		handler = slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level})
	}
	slog.SetDefault(slog.New(handler))
}
