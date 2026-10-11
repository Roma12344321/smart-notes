package conn_manager

import (
	"context"
	"fmt"

	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/800-lbs/smart-notes/internal/config"
	"github.com/800-lbs/smart-notes/internal/stats"
)

type ConnManager struct {
	conn *pgxpool.Pool
}

func New(postgres config.Postgres, poolCfg config.PostgresConn) (*ConnManager, error) {
	ctx := context.Background()

	conn, err := newPGConn(
		ctx,
		poolCfg,
		postgres.Host,
		postgres.Port,
		postgres.DBName,
		postgres.User,
		postgres.Password,
	)
	if err != nil {
		return nil, fmt.Errorf("newPGConn: %w", err)
	}

	return &ConnManager{conn: conn}, nil
}

func (m *ConnManager) GetConn() *pgxpool.Pool {
	return m.conn
}

func newPGConn(
	ctx context.Context,
	poolCfg config.PostgresConn,
	host string,
	port int,
	dbName, user, password string,
) (*pgxpool.Pool, error) {
	pgConfig, err := pgxpool.ParseConfig(fmt.Sprintf(
		"host=%s port=%d dbname=%s sslmode=disable user=%s password=%s",
		host, port, dbName, user, password))
	if err != nil {
		return nil, fmt.Errorf("failed to parse dsn: %w", err)
	}

	pgConfig.ConnConfig.Tracer = otelpgx.NewTracer(
		otelpgx.WithTrimSQLInSpanName(),
	)

	pgConfig.MaxConns = int32(poolCfg.MaxConns)
	pgConfig.MinConns = int32(poolCfg.MinConns)
	pgConfig.MaxConnIdleTime = poolCfg.MaxConnIdleTime
	pgConfig.MaxConnLifetime = poolCfg.MaxConnLifetime
	pgConfig.HealthCheckPeriod = poolCfg.HealthCheckPeriod

	pool, err := pgxpool.NewWithConfig(ctx, pgConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to pgxpool: %w", err)
	}

	if err = pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("failed to ping db: %w", err)
	}

	prometheus.MustRegister(
		stats.NewStatsCollector(fmt.Sprintf("%s:%d", host, port), dbName, pool),
	)

	return pool, nil
}

func (m *ConnManager) Close() {
	m.conn.Close()
}
