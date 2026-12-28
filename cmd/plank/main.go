// Command plank runs the Plank game-tracking server.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	_ "time/tzdata"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/igdb"
	"github.com/koenvanzuijlen/plank/internal/server"
)

// version is the release version of Plank, for example "1.0.0". The build sets it with
// -ldflags "-X main.version=…". A build without that flag reports "dev".
var version = "dev"

// main runs the server. With the argument "healthcheck", main checks a running server instead and exits with 1 if the
// server is not healthy.
func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		if err := runHealthcheck(); err != nil {
			fmt.Fprintln(os.Stderr, "Healthcheck failed:", err)
			os.Exit(1)
		}
		return
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))
	if err := run(logger); err != nil {
		logger.Error("Fatal error", "error", err)
		os.Exit(1)
	}
}

// run starts Plank and stops it at an interrupt or SIGTERM. The HTTP server stops first, then the tasks, then the
// database. Returns an error if a setting is wrong, the database does not open, or serve fails.
func run(logger *slog.Logger) error {
	logger.Info("Starting Plank", "version", version)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := loadConfig(os.LookupEnv)
	if err != nil {
		return fmt.Errorf("load settings: %w", err)
	}

	store, err := database.Open(ctx, logger, cfg.DatabasePath)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer func() {
		_ = store.Close()
	}()

	client := igdb.New(cfg.TwitchClientID, cfg.TwitchClientSecret)

	app := server.New(logger, store, client, server.Config{
		Version:         version,
		SecureCookies:   cfg.SecureCookies,
		RefreshSchedule: cfg.RefreshSchedule,
	})

	tasksCtx, cancelTasks := context.WithCancel(ctx)
	var tasks sync.WaitGroup
	defer func() {
		cancelTasks()
		tasks.Wait()
	}()
	tasks.Go(func() {
		app.RunTasks(tasksCtx)
	})

	return serve(ctx, logger, cfg.Port, app)
}

// serve answers HTTP requests with handler on port until ctx ends. It then stops accepting requests and waits up to 10
// seconds for the open requests. Returns an error if the port is not available, the server stops, or open requests take
// too long.
func serve(ctx context.Context, logger *slog.Logger, port string, handler http.Handler) error {
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	ln, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	logger.Info("Server listening", "addr", ln.Addr())

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Serve(ln)
	}()

	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("listen: %w", err)
		}
	case <-ctx.Done():
		logger.Info("Server shutting down")
		// Shutdown the server with a timeout for ongoing requests.
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown: %w", err)
		}
	}
	return nil
}
