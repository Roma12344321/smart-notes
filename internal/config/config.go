package config

import (
	"time"

	"github.com/kelseyhightower/envconfig"
)

type Config struct {
	Logger  Logger
	Tracing Tracing
	Server  struct {
		ServerBind  string `envconfig:"SERVER_BIND" default:":9090"`
		HealthBind  string `envconfig:"BIND_HEALTH" default:":9091"`
		MetricsBind string `envconfig:"BIND_METRICS" default:":9093"`
	}
	PostgresConn PostgresConn
	Producer     struct {
		Brokers    []string `envconfig:"PRODUCER_BROKERS" default:"localhost:9092"`
		ClientID   string   `envconfig:"PRODUCER_CLIENT_ID" default:"sn-kafka-producer"`
		MaxRetries int      `envconfig:"PRODUCER_MAX_RETRIES" default:"5"`
		TopicNotes string   `envconfig:"PRODUCER_TOPIC_NOTES" default:"notes.ingest"`
	}
	Files struct {
		MaxUploadSize int64 `envconfig:"FILES_MAX_UPLOAD_SIZE" default:"10485760"`
	}
	S3 struct {
		Endpoint  string `envconfig:"S3_ENDPOINT" default:"http://localhost:3900"`
		Region    string `envconfig:"S3_REGION" default:"garage"`
		Bucket    string `envconfig:"S3_BUCKET" required:"true"`
		AccessKey string `envconfig:"S3_ACCESS_KEY" required:"true"`
		SecretKey string `envconfig:"S3_SECRET_KEY" required:"true"`
	}
	Postgres Postgres

	JWTSecret        string        `envconfig:"JWT_SECRET" required:"true"`
	TelegramBotToken string        `envconfig:"TELEGRAM_BOT_TOKEN" required:"true"`
	InitDataMaxAge   time.Duration `envconfig:"INITDATA_MAX_AGE" default:"24h"`
	Centrifugo       struct {
		TokenSecret string        `envconfig:"CENTRIFUGO_TOKEN_SECRET" required:"true"`
		TokenTTL    time.Duration `envconfig:"CENTRIFUGO_TOKEN_TTL" default:"1h"`
	}
}

type Logger struct {
	LogLevel  string `envconfig:"LOGGER_LEVEL" default:"debug"`
	LogFormat string `envconfig:"LOGGER_FORMAT" default:"console"`
}

type PostgresConn struct {
	MaxConns          int           `envconfig:"POSTGRES_MAX_CONNS" default:"25"`
	MinConns          int           `envconfig:"POSTGRES_MIN_CONNS" default:"5"`
	MaxConnIdleTime   time.Duration `envconfig:"POSTGRES_MAX_CONN_IDLE_TIME" default:"5m"`
	MaxConnLifetime   time.Duration `envconfig:"POSTGRES_MAX_CONN_LIFE_TIME" default:"1h"`
	HealthCheckPeriod time.Duration `envconfig:"POSTGRES_HEALTH_CHECK_PERIOD" default:"1m"`
}

type Postgres struct {
	Host     string `envconfig:"POSTGRES_HOST" required:"true"`
	Port     int    `envconfig:"POSTGRES_PORT" required:"true"`
	DBName   string `envconfig:"POSTGRES_DB_NAME" required:"true"`
	User     string `envconfig:"POSTGRES_USER" required:"true"`
	Password string `envconfig:"POSTGRES_PASSWORD" required:"true"`
}

//nolint:wrapcheck
func Parse() (*Config, error) {
	cfg := &Config{}

	err := envconfig.Process("", cfg)
	if err != nil {
		return nil, err
	}

	return cfg, nil
}

type MigrationConfig struct {
	Postgres Postgres
	Logger   Logger
}

//nolint:wrapcheck
func ParseMigrationConfig() (*MigrationConfig, error) {
	cfg := &MigrationConfig{}

	err := envconfig.Process("", cfg)
	if err != nil {
		return nil, err
	}

	return cfg, nil
}

type Tracing struct {
	OtelEndpoint string `envconfig:"OTEL_ENDPOINT" default:"localhost:4318"`
	ServiceName  string `envconfig:"OTEL_SERVICE_NAME" default:"smart_notes"`
}

type ConsumerConfig struct {
	Logger            Logger
	Tracing           Tracing
	Postgres          Postgres
	PostgresConn      PostgresConn
	Brokers           []string `envconfig:"BROKERS" default:"localhost:9092"`
	ClientID          string   `envconfig:"CLIENT_ID" default:"sn-kafka-consumer"`
	GroupID           string   `envconfig:"GROUP_ID" default:"sn-graph-results"`
	TopicGraphResults string   `envconfig:"TOPIC_GRAPH_RESULTS" default:"notes.graph.results"`
	OffsetInitial     string   `envconfig:"OFFSET_INITIAL" default:"oldest"`
	Centrifugo        struct {
		APIURL  string        `envconfig:"CENTRIFUGO_API_URL" required:"true"`
		APIKey  string        `envconfig:"CENTRIFUGO_API_KEY" required:"true"`
		Timeout time.Duration `envconfig:"CENTRIFUGO_TIMEOUT" default:"5s"`
	}
}

//nolint:wrapcheck
func ParseConsumerConfig() (*ConsumerConfig, error) {
	cfg := &ConsumerConfig{}

	err := envconfig.Process("CONSUMER", cfg)
	if err != nil {
		return nil, err
	}

	return cfg, nil
}
