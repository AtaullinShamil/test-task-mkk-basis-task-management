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

	"github.com/shamil/test-task-mkk-basis-task-management/internal/app"
	"github.com/shamil/test-task-mkk-basis-task-management/internal/config"
	"github.com/shamil/test-task-mkk-basis-task-management/internal/database"
	"github.com/shamil/test-task-mkk-basis-task-management/internal/email"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "emailmock" {
		startEmailMock()
		return
	}

	cfg, err := config.Load(os.Getenv("CONFIG_PATH"))
	if err != nil {
		slog.Error("load config", "error", err)
		os.Exit(1)
	}

	ctx := context.Background()
	db, err := database.OpenMySQL(ctx, cfg.MySQL)
	if err != nil {
		slog.Error("connect mysql", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	rdb, err := database.OpenRedis(ctx, cfg.Redis)
	if err != nil {
		slog.Error("connect redis", "error", err)
		os.Exit(1)
	}
	if rdb != nil {
		defer rdb.Close()
	}

	api := app.New(cfg, db, rdb)
	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           api.Router(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		slog.Info("api started", "addr", cfg.HTTPAddr)
		serverErr <- srv.ListenAndServe()
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	select {
	case <-stop:
	case err := <-serverErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("http server", "error", err)
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("graceful shutdown", "error", err)
	}
}

func startEmailMock() {
	addr := os.Getenv("EMAIL_MOCK_ADDR")
	if addr == "" {
		addr = ":8090"
	}
	slog.Info("email mock started", "addr", addr)
	if err := http.ListenAndServe(addr, email.MockHandler()); err != nil {
		slog.Error("email mock", "error", err)
	}
}
