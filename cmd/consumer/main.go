package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/IBM/sarama"
	"golang.org/x/sync/errgroup"

	"github.com/800-lbs/smart-notes/internal/clients/centrifugo"
	"github.com/800-lbs/smart-notes/internal/config"
	graphService "github.com/800-lbs/smart-notes/internal/service/graphs"
	connManager "github.com/800-lbs/smart-notes/internal/storage/postgres/conn-manager"
	graphStorage "github.com/800-lbs/smart-notes/internal/storage/postgres/graphs"
	txmanager "github.com/800-lbs/smart-notes/internal/storage/postgres/tx-manager"
	"github.com/800-lbs/smart-notes/internal/tracing"
	kafkaTransport "github.com/800-lbs/smart-notes/internal/transport/kafka"
	"github.com/800-lbs/smart-notes/internal/transport/kafka/handler/graphresults"
)

//nolint:errcheck,cyclop
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.ParseConsumerConfig()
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

	cfClient := centrifugo.NewClient(cfg.Centrifugo.APIURL, cfg.Centrifugo.APIKey, cfg.Centrifugo.Timeout)

	txManager := txmanager.New(connMng)
	graphSt := graphStorage.New(connMng)
	graphSvc := graphService.New(logger, graphSt, cfClient, txManager)

	ingestedHandler := graphresults.NewIngestedHandler(graphSvc, logger)
	failedHandler := graphresults.NewFailedHandler(graphSvc, logger)
	deletedHandler := graphresults.NewDeletedHandler(graphSvc, logger)

	router := kafkaTransport.NewRouter()
	kafkaTransport.Register(router, cfg.TopicGraphResults, ingestedHandler, "NoteGraphIngested")
	kafkaTransport.Register(router, cfg.TopicGraphResults, failedHandler, "NoteGraphFailed")
	kafkaTransport.Register(router, cfg.TopicGraphResults, deletedHandler, "NoteGraphDeleted")

	group, err := kafkaTransport.NewConsumerGroup(cfg)
	if err != nil {
		logger.Fatal().Err(err).Msg("could not create kafka consumer group")
	}

	consumer := kafkaTransport.NewConsumer(group, router, logger)

	errG, gCtx := errgroup.WithContext(ctx)

	errG.Go(func() error {
		for {
			select {
			case groupErr, ok := <-group.Errors():
				if !ok {
					return nil
				}
				logger.Error().Err(groupErr).Msg("kafka consumer group error")
			case <-gCtx.Done():
				return nil
			}
		}
	})

	errG.Go(func() error {
		logger.Info().
			Str("topic", cfg.TopicGraphResults).
			Str("groupID", cfg.GroupID).
			Msg("Starting consumer")

		err := consumer.Run(gCtx)
		if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, sarama.ErrClosedConsumerGroup) {
			return fmt.Errorf("consumer error: %w", err)
		}

		return nil
	})

	if err = errG.Wait(); err != nil {
		logger.Error().Err(err).Msg("error during consumer execution")
	}

	if err := group.Close(); err != nil {
		logger.Error().Err(err).Msg("failed to close consumer group")
	}

	logger.Info().Msg("all services stopped gracefully")
}
