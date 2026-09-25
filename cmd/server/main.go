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
	connManager "github.com/800-lbs/smart-notes/internal/storage/conn-manager"
	"github.com/800-lbs/smart-notes/internal/tracing"
	server "github.com/800-lbs/smart-notes/internal/transport/http"
)

const shutdownTimeout = 15 * time.Second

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

	srv := server.New()
	metricsServer := echo.New()
	metricsServer.GET("/metrics", echoprometheus.NewHandler())

	errG, gCtx := errgroup.WithContext(ctx)

	errG.Go(func() error {
		logger.Info().Msg(fmt.Sprintf("Starting server at %s", cfg.Server.ServerBind))

		if err := srv.Start(gCtx, cfg.Server.ServerBind, "smart_notes", shutdownTimeout); err != nil {
			return fmt.Errorf("server error: %w", err)
		}

		return nil
	})

	errG.Go(func() error {
		sc := echo.StartConfig{
			Address:         cfg.Server.MetricsBind,
			GracefulTimeout: shutdownTimeout,
			HideBanner:      true,
			HidePort:        true,
		}

		logger.Info().Msg(fmt.Sprintf("Starting metrics server at %s", cfg.Server.MetricsBind))

		if err := sc.Start(gCtx, metricsServer); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("metrics server error: %w", err)
		}

		return nil
	})

	if err = errG.Wait(); err != nil {
		logger.Error().Err(err).Msg("error during server execution")
	}

	logger.Info().Msg("all services stopped gracefully")
}
