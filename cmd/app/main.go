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

	"github.com/MrQwerty13/Card_N_Learning/internal/adapter/httpapi"
	"github.com/MrQwerty13/Card_N_Learning/internal/adapter/oauth"
	"github.com/MrQwerty13/Card_N_Learning/internal/adapter/sqlite"
	"github.com/MrQwerty13/Card_N_Learning/internal/adapter/translate"
	"github.com/MrQwerty13/Card_N_Learning/internal/config"
	"github.com/MrQwerty13/Card_N_Learning/internal/port"
	"github.com/MrQwerty13/Card_N_Learning/internal/usecase"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	if err := run(logger); err != nil {
		logger.Error("fatal error", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	db, err := sqlite.Open(cfg.DBPath)
	if err != nil {
		return err
	}
	defer db.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := sqlite.Migrate(ctx, db); err != nil {
		return err
	}
	clock := port.SystemClock{}

	users := sqlite.NewUserRepo(db)
	sessions := sqlite.NewSessionRepo(db)
	var oauthProvider port.OAuthProvider
	if cfg.YandexClientID != "" && cfg.YandexClientSecret != "" {
		oauthProvider = oauth.NewYandex(cfg.YandexClientID, cfg.YandexClientSecret)
	} else {
		logger.Warn("yandex oauth not configured — login disabled " +
			"(set YANDEX_CLIENT_ID and YANDEX_CLIENT_SECRET)")
	}
	authSvc := usecase.NewAuthService(users, sessions, oauthProvider, clock)

	decks := sqlite.NewDeckRepo(db)
	cards := sqlite.NewCardRepo(db)
	cache := sqlite.NewCacheRepo(db)

	translator, providerName, err := translate.New(cfg.TranslateProvider, nil)
	if err != nil {
		return err
	}
	translateSvc := usecase.NewTranslateService(cache, translator, providerName, clock, 0)
	reviews := sqlite.NewReviewRepo(db)
	mux := httpapi.New(httpapi.Deps{
		Decks:             usecase.NewDeckService(decks, cards, clock),
		Cards:             usecase.NewCardService(decks, cards, clock),
		Translate:         translateSvc,
		Imports:           usecase.NewImportService(decks, cards, translateSvc, clock),
		Study:             usecase.NewStudyService(decks, cards, reviews, clock),
		Stats:             usecase.NewStatsService(decks, cards, reviews, clock),
		Backup:            usecase.NewBackupService(decks, cards, reviews, clock),
		Auth:              authSvc,
		YandexRedirectURI: cfg.YandexRedirectURI,
		Clock:             clock,
	})
	srv := &http.Server{
		Addr:              cfg.Addr(),
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("server starting", "addr", srv.Addr, "db", cfg.DBPath,
			"translate_provider", cfg.TranslateProvider)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
