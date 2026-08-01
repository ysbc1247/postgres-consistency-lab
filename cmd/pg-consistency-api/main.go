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

	"github.com/ysbc1247/postgres-consistency-lab/internal/api"
	"github.com/ysbc1247/postgres-consistency-lab/internal/database"
	"github.com/ysbc1247/postgres-consistency-lab/internal/platform"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	pool, err := database.OpenPool(ctx)
	if err != nil {
		logger.Error("connect to PostgreSQL", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	runtime := platform.New(pool)
	if err := runtime.Sandboxes.VerifyLab(ctx); err != nil {
		logger.Error("verify lab marker", "error", err, "hint", "run make bootstrap")
		os.Exit(1)
	}
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := runtime.Close(cleanupCtx); err != nil {
			logger.Error("clean up managed runtime", "error", err)
		}
	}()

	address := os.Getenv("API_ADDR")
	if address == "" {
		address = "127.0.0.1:18082"
	}
	server := &http.Server{
		Addr:              address,
		Handler:           api.NewPlatformServer(runtime, logger),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      20 * time.Minute,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
	}()

	logger.Info("API listening", "address", address)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("serve API", "error", err)
		os.Exit(1)
	}
}
