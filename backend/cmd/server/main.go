package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/remembermewho/personal-task-tracker/backend/internal/auth"
	"github.com/remembermewho/personal-task-tracker/backend/internal/bot"
	"github.com/remembermewho/personal-task-tracker/backend/internal/config"
	"github.com/remembermewho/personal-task-tracker/backend/internal/db"
	"github.com/remembermewho/personal-task-tracker/backend/internal/httpapi"
	"github.com/remembermewho/personal-task-tracker/backend/internal/scheduler"
	"github.com/remembermewho/personal-task-tracker/backend/internal/store"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func newLogger(cfg config.Config) *slog.Logger {
	if cfg.IsProduction() {
		return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	}
	return slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("invalid configuration:\n%w", err)
	}
	log := newLogger(cfg)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool); err != nil {
		return err
	}

	st := store.New(pool)
	created, err := auth.EnsureAdmin(ctx, st, cfg.AdminLogin, cfg.AdminPassword, cfg.DefaultTimezone)
	if err != nil {
		return err
	}
	if created {
		log.Info("admin account created", "login", cfg.AdminLogin)
	}

	hasher := auth.NewHasher(cfg.SessionSecret)
	sessions := auth.NewSessions(st, hasher, cfg.IsProduction(), time.Now, log)

	var telegram *bot.Bot
	if cfg.BotToken != "" {
		telegram, err = bot.New(bot.Options{
			Token:  cfg.BotToken,
			AppURL: cfg.AppURL,
			Store:  st,
			Hasher: hasher,
			Log:    log,
		})
		if err != nil {
			return err
		}
	} else {
		log.Warn("BOT_TOKEN is empty: telegram bot, reminders and digests are disabled")
	}

	apiOptions := httpapi.Options{
		Store:           st,
		Sessions:        sessions,
		Hasher:          hasher,
		AppURL:          cfg.AppURL,
		DefaultTimezone: cfg.DefaultTimezone,
		Log:             log,
	}
	if telegram != nil {
		apiOptions.Notifier = telegram
		apiOptions.Collab = telegram.Collab()
		apiOptions.BotUsername = cfg.BotUsername
	}
	api := httpapi.New(apiOptions)

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           api.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	var wg sync.WaitGroup
	errCh := make(chan error, 1)

	wg.Add(1)
	go func() {
		defer wg.Done()
		log.Info("http server listening", "addr", cfg.HTTPAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("http server: %w", err)
		}
	}()

	if telegram != nil {
		wg.Add(2)
		go func() {
			defer wg.Done()
			telegram.Run(ctx)
		}()
		go func() {
			defer wg.Done()
			scheduler.New(st, telegram, log, time.Now).Run(ctx)
		}()
	}

	select {
	case <-ctx.Done():
	case err = <-errCh:
		stop()
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if shutdownErr := srv.Shutdown(shutdownCtx); shutdownErr != nil {
		log.Error("http shutdown", "err", shutdownErr)
	}
	wg.Wait()
	log.Info("stopped")
	return err
}
