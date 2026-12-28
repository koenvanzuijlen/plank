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
	"strconv"
	"sync"
	"syscall"
	"time"

	_ "time/tzdata"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/igdb"
	"github.com/koenvanzuijlen/plank/internal/schedule"
	"github.com/koenvanzuijlen/plank/internal/server"
)

// version is the release version of Plank, for example "1.0.0". The build sets it with
// -ldflags "-X main.version=…". A build without that flag reports "dev".
var version = "dev"

// defaultRefreshSchedule is the cron expression of the IGDB refresh when IGDB_REFRESH_SCHEDULE is not set: every day at
// 04:00 in the server time zone.
const defaultRefreshSchedule = "0 4 * * *"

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

// run starts the Plank server and handles graceful shutdown.
func run(logger *slog.Logger) error {
	logger.Info("Starting Plank", "version", version)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dbPath := envOrDefault("DATABASE_PATH", "plank.db")
	store, err := database.Open(ctx, logger, dbPath)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer func() {
		_ = store.Close()
	}()

	clientID, ok := os.LookupEnv("TWITCH_CLIENT_ID")
	if !ok || clientID == "" {
		return errors.New("TWITCH_CLIENT_ID is required (see .env.example)")
	}
	clientSecret, ok := os.LookupEnv("TWITCH_CLIENT_SECRET")
	if !ok || clientSecret == "" {
		return errors.New("TWITCH_CLIENT_SECRET is required (see .env.example)")
	}
	client := igdb.New(clientID, clientSecret)

	secureCookies, err := envBool("SECURE_COOKIES", false)
	if err != nil {
		return err
	}

	refreshSchedule, err := schedule.Parse(
		envOrDefault("IGDB_REFRESH_SCHEDULE", defaultRefreshSchedule),
	)
	if err != nil {
		return fmt.Errorf("IGDB_REFRESH_SCHEDULE must be a cron expression or \"off\": %w", err)
	}

	app := server.New(logger, store, client, server.Config{
		Version:         version,
		SecureCookies:   secureCookies,
		RefreshSchedule: refreshSchedule,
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

	port := envOrDefault("PORT", "8080")
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           app,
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

// envOrDefault returns the value of the environment variable specified by key, or the provided defaultValue if the
// environment variable is not set.
func envOrDefault(key, defaultValue string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return defaultValue
}

// envBool returns the environment variable key as a boolean, or defaultValue if the variable is not set.
// It accepts the values of strconv.ParseBool, such as true, false, 1 and 0.
// Returns an error if the value is not a boolean.
func envBool(key string, defaultValue bool) (bool, error) {
	value, exists := os.LookupEnv(key)
	if !exists {
		return defaultValue, nil
	}

	b, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("%s must be true or false: %w", key, err)
	}
	return b, nil
}
