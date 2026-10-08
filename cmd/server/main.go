package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/labstack/echo-contrib/v5/echoprometheus"
	"github.com/labstack/echo/v5"
	"golang.org/x/sync/errgroup"

	"github.com/800-lbs/smart-notes/internal/config"
	"github.com/800-lbs/smart-notes/internal/jwt"
	authService "github.com/800-lbs/smart-notes/internal/service/auth"
	connManager "github.com/800-lbs/smart-notes/internal/storage/conn-manager"
	oauthconnections "github.com/800-lbs/smart-notes/internal/storage/oauth-connections"
	txmanager "github.com/800-lbs/smart-notes/internal/storage/tx-manager"
	"github.com/800-lbs/smart-notes/internal/storage/users"
	"github.com/800-lbs/smart-notes/internal/tracing"
	server "github.com/800-lbs/smart-notes/internal/transport/http"
	authHandler "github.com/800-lbs/smart-notes/internal/transport/http/handler/auth"
	"github.com/800-lbs/smart-notes/internal/transport/http/middleware"
)

const shutdownTimeout = 15 * time.Second

//nolint:errcheck
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Parse()
	if err != nil {
		panic(err)
	}

	logger := config.InitLogger(cfg.Logger)

	tracer, err := tracing.InitTracer(ctx, cfg)
	if err != nil {
		logger.Fatal().Err(err).Msg("failed to init tracer")
	}

	defer tracer.Shutdown(context.Background())

	connMng, err := connManager.New(cfg)
	if err != nil {
		logger.Fatal().Err(err).Msg("could not create connection manager")
	}
	defer connMng.Close()

	usersStorage := users.New(connMng)

	jwtManager := jwt.New(cfg.JWTSecret)
	oauthStorage := oauthconnections.New(connMng)
	txManager := txmanager.New(connMng)

	authSvc := authService.New(jwtManager, usersStorage, oauthStorage, txManager, authService.Config{
		BotToken:       cfg.TelegramBotToken,
		InitDataMaxAge: cfg.InitDataMaxAge,
	})

	authHndlr := authHandler.New(authSvc)

	requestDump := middleware.NewRequestDump(logger)

	srv := server.New(requestDump).
		WithAuthHandler(authHndlr).
		WithSwagger()

	metricsServer := echo.New()
	metricsServer.GET("/metrics", echoprometheus.NewHandler())

	errG, gCtx := errgroup.WithContext(ctx)

	errG.Go(func() error {
		logger.Info().Msg("Starting server at " + cfg.Server.ServerBind)

		if err := srv.Start(gCtx, cfg.Server.ServerBind, "smart_notes", shutdownTimeout); err != nil {
			return fmt.Errorf("server error: %w", err)
		}

		return nil
	})

	errG.Go(func() error {
		startConfig := echo.StartConfig{
			Address:         cfg.Server.MetricsBind,
			GracefulTimeout: shutdownTimeout,
			HideBanner:      true,
			HidePort:        true,
		}

		logger.Info().Msg("Starting metrics server at " + cfg.Server.MetricsBind)

		if err := startConfig.Start(gCtx, metricsServer); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("metrics server error: %w", err)
		}

		return nil
	})

	if err = errG.Wait(); err != nil {
		logger.Error().Err(err).Msg("error during server execution")
	}

	logger.Info().Msg("all services stopped gracefully")
}
