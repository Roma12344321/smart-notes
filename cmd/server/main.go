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

	"github.com/800-lbs/smart-notes/internal/clients/graphiti"
	"github.com/800-lbs/smart-notes/internal/config"
	"github.com/800-lbs/smart-notes/internal/jwt"
	"github.com/800-lbs/smart-notes/internal/kafka"
	notesPublisher "github.com/800-lbs/smart-notes/internal/kafka/publisher/notes"
	agentService "github.com/800-lbs/smart-notes/internal/service/agent"
	authService "github.com/800-lbs/smart-notes/internal/service/auth"
	eventsService "github.com/800-lbs/smart-notes/internal/service/events"
	filesService "github.com/800-lbs/smart-notes/internal/service/files"
	graphsService "github.com/800-lbs/smart-notes/internal/service/graphs"
	notesService "github.com/800-lbs/smart-notes/internal/service/notes"
	connManager "github.com/800-lbs/smart-notes/internal/storage/postgres/conn-manager"
	filesStorage "github.com/800-lbs/smart-notes/internal/storage/postgres/files"
	graphStorage "github.com/800-lbs/smart-notes/internal/storage/postgres/graphs"
	messagesStorage "github.com/800-lbs/smart-notes/internal/storage/postgres/messages"
	notesStorage "github.com/800-lbs/smart-notes/internal/storage/postgres/notes"
	oauthconnections "github.com/800-lbs/smart-notes/internal/storage/postgres/oauth-connections"
	txmanager "github.com/800-lbs/smart-notes/internal/storage/postgres/tx-manager"
	"github.com/800-lbs/smart-notes/internal/storage/postgres/users"
	"github.com/800-lbs/smart-notes/internal/storage/s3"
	"github.com/800-lbs/smart-notes/internal/tracing"
	server "github.com/800-lbs/smart-notes/internal/transport/http"
	agentHandler "github.com/800-lbs/smart-notes/internal/transport/http/handler/agent"
	authHandler "github.com/800-lbs/smart-notes/internal/transport/http/handler/auth"
	filesHandler "github.com/800-lbs/smart-notes/internal/transport/http/handler/files"
	graphsHandler "github.com/800-lbs/smart-notes/internal/transport/http/handler/graphs"
	notesHandler "github.com/800-lbs/smart-notes/internal/transport/http/handler/notes"
	"github.com/800-lbs/smart-notes/internal/transport/http/middleware"
)

const shutdownTimeout = 15 * time.Second

//nolint:errcheck,funlen,cyclop
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Parse()
	if err != nil {
		panic(err)
	}

	logger := config.InitLogger(cfg.Logger)

	tracer, err := tracing.InitTracer(ctx, cfg.Tracing)
	if err != nil {
		logger.Fatal().Err(err).Msg("failed to init tracer")
	}
	defer tracer.Shutdown(context.Background())

	connMng, err := connManager.New(cfg.Postgres, cfg.PostgresConn)
	if err != nil {
		logger.Fatal().Err(err).Msg("could not create connection manager")
	}
	defer connMng.Close()

	txManager := txmanager.New(connMng)
	usersStorage := users.New(connMng)
	oauthStorage := oauthconnections.New(connMng)
	filesSt := filesStorage.New(connMng)

	s3Client, err := s3.New(ctx, cfg)
	if err != nil {
		logger.Fatal().Err(err).Msg("could not create s3 client")
	}

	producer, err := kafka.NewProducer(cfg)
	if err != nil {
		logger.Fatal().Err(err).Msg("could not create kafka producer")
	}
	defer producer.Close()

	notesPubl := notesPublisher.NewPublisher(cfg, producer)

	eventsRec := eventsService.New(logger, connMng)

	filesSvc := filesService.New(logger, filesSt, s3Client).
		WithEvents(eventsRec)

	jwtManager := jwt.New(cfg.JWTSecret)
	authSvc := authService.New(cfg, jwtManager, usersStorage, oauthStorage, txManager).
		WithEvents(eventsRec)

	notesSt := notesStorage.New(connMng)
	notesSvc := notesService.New(notesSt, filesSt, notesPubl, txManager).
		WithEvents(eventsRec)

	// чтение materialized view графа; publish-клиент на сервере не нужен
	graphSt := graphStorage.New(connMng)
	graphsSvc := graphsService.New(logger, graphSt, nil, txManager)

	graphitiClient := graphiti.New(cfg.Graphiti.URL, cfg.Graphiti.Timeout)
	messagesSt := messagesStorage.New(connMng)
	agentSvc := agentService.New(logger, messagesSt, graphitiClient, txManager).
		WithEvents(eventsRec)

	authHndlr := authHandler.New(authSvc)
	filesHndlr := filesHandler.New(cfg, filesSvc)
	notesHndlr := notesHandler.New(notesSvc)
	graphsHndlr := graphsHandler.New(graphsSvc)
	agentHndlr := agentHandler.New(agentSvc)

	requestDump := middleware.NewRequestDump(logger)
	authMw := middleware.NewAuthMiddleware(jwtManager)

	srv := server.New(requestDump, authMw).
		WithAuthHandler(authHndlr).
		WithFilesHandler(filesHndlr).
		WithNotesHandler(notesHndlr).
		WithGraphsHandler(graphsHndlr).
		WithAgentHandler(agentHndlr).
		WithSwagger()

	metricsServer := echo.New()
	metricsServer.GET("/metrics", echoprometheus.NewHandler())

	healthServer := echo.New()
	healthServer.GET("/health", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, "ok")
	})

	errG, gCtx := errgroup.WithContext(ctx)

	errG.Go(func() error {
		logger.Info().Msg("Starting server at " + cfg.Server.ServerBind)

		if err := srv.Start(gCtx, cfg.Server.ServerBind, cfg.Tracing.ServiceName, shutdownTimeout); err != nil {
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

	errG.Go(func() error {
		startConfig := echo.StartConfig{
			Address:         cfg.Server.HealthBind,
			GracefulTimeout: shutdownTimeout,
			HideBanner:      true,
			HidePort:        true,
		}

		logger.Info().Msg("Starting health server at " + cfg.Server.HealthBind)

		if err := startConfig.Start(gCtx, healthServer); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("health server error: %w", err)
		}

		return nil
	})

	if err = errG.Wait(); err != nil {
		logger.Error().Err(err).Msg("error during server execution")
	}

	logger.Info().Msg("all services stopped gracefully")
}
