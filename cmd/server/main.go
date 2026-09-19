package main

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Roma12344321/smart-notes/internal/tracing"
	"github.com/labstack/echo-contrib/v5/echoprometheus"
	"github.com/labstack/echo/v5"
	"golang.org/x/sync/errgroup"

	"github.com/Roma12344321/smart-notes/internal/config"
	connManager "github.com/Roma12344321/smart-notes/internal/storage/conn-manager"
)

const shutdownTimeout = 15 * time.Second

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Parse()
	if err != nil {
		panic(err)
	}

	logger := config.Logger(cfg)
	tracer, err := tracing.InitTracer(ctx, cfg)
	if err != nil {
		logger.Fatal().Err(err).Msg("failed to init tracer")
	}

	connMng, err := connManager.New(cfg)
	if err != nil {
		logger.Fatal().Err(err).Msg("could not create connection manager")
	}
	defer connMng.Close()

	appServer := echo.New()
	appServer.Use(echoprometheus.NewMiddleware("smart_notes"))
	// e.Use(otelecho.Middleware("smart_notes"))
	appServer.GET("/", func(c *echo.Context) error {
		if rand.Int()%2 == 0 {
			return c.String(http.StatusInternalServerError, "Hello, World!")
		}
		return c.String(http.StatusOK, "smart_notes")
	})

	metricsServer := echo.New()
	metricsServer.GET("/metrics", echoprometheus.NewHandler())

	errG, gCtx := errgroup.WithContext(ctx)

	errG.Go(func() error {
		sc := echo.StartConfig{
			Address:         cfg.Server.ServerBind,
			GracefulTimeout: shutdownTimeout,
			HideBanner:      true,
			HidePort:        true,
		}

		logger.Info().Msg(fmt.Sprintf("Starting server at %s", cfg.Server.ServerBind))
		if err := sc.Start(gCtx, appServer); err != nil && !errors.Is(err, http.ErrServerClosed) {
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
		logger.Fatal().Err(err).Msg("error during server execution")
	}

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer shutdownCancel()

	shutdownErrG, shutdownErrGCtx := errgroup.WithContext(shutdownCtx)

	shutdownErrG.Go(func() error {
		if err := tracer.Shutdown(shutdownErrGCtx); err != nil {
			return fmt.Errorf("shutdown tracer error: %w", err)
		}

		return nil
	})

	if err = shutdownErrG.Wait(); err != nil {
		logger.Fatal().Err(err).Msg("shutdownErrG.Wait")
	}

	logger.Info().Msg("all services stopped gracefully")
}
