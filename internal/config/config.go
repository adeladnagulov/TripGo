package config

import (
	"fmt"
	"log/slog"
	"time"

	"github.com/caarlos0/env"
)

type Config struct {
	HttpAddr                      string        `env:"HTTP_ADDR" envDefault:"8080"`
	HttpReadTimeout               time.Duration `env:"HTTP_READ_TIMEOUT" envDefault:"10s"`
	HttpReadHeaderTimeout         time.Duration `env:"HTTP_READ_HEADER_TIMEOUT" envDefault:"5s"`
	HttpWriteTimeout              time.Duration `env:"HTTP_WRITE_TIMEOUT" envDefault:"30s"`
	HttpIdleTimeout               time.Duration `env:"HTTP_IDLE_TIMEOUT" envDefault:"60s"`
	LogLevel                      string        `env:"LOG_LEVEL" envDefault:"info"`
	ShutdownTimeout               time.Duration `env:"SHUTDOWN_TIMEOUT" envDefault:"10s"`
	DatabaseUrl                   string        `env:"DATABASE_URL,required"`
	DatabaseMaxConns              int           `env:"DATABASE_MAX_CONNS" envDefault:"10"`
	DatabaseMinConns              int           `env:"DATABASE_MIN_CONNS" envDefault:"2"`
	DatabaseMaxConnsLifetime      time.Duration `env:"DATABASE_MAX_CONN_LIFETIME" envDefault:"30m"`
	DatabaseConnectTimeout        time.Duration `env:"DATABASE_CONNECT_TIMEOUT" envDefault:"5s"`
	DatabaseQueryTimeout          time.Duration `env:"DATABASE_QUERY_TIMEOUT" envDefault:"3s"`
	OtelServiceName               string        `env:"OTEL_SERVICE_NAME" envDefault:"trip-service"`
	OtelExporterEndpoint          string        `env:"OTEL_EXPORTER_OTLP_ENDPOINT" envDefault:"http://localhost:22318"`
	OtelExporterProtocol          string        `env:"OTEL_EXPORTER_OTLP_PROTOCOL" envDefault:"http/protobuf"`
	OtelResourceAttrs             string        `env:"OTEL_RESOURCE_ATTRIBUTES" envDefault:"service.namespace=tripgo,deployment.environment=local"`
	OtelTracesSampler             string        `env:"OTEL_TRACES_SAMPLER" envDefault:"parentbased_always_on"`
	PositionCheckInterval         time.Duration `env:"POSITION_CHECK_INTERVAL" envDefault:"30s"`
	PositionStaleAfter            time.Duration `env:"POSITION_STALE_AFTER" envDefault:"60s"`
	PositionWorkers               int           `env:"POSITION_WORKERS" envDefault:"4"`
	PositionQueueSize             int           `env:"POSITION_QUEUE_SIZE" envDefault:"100"`
	PushHTTPURL                   string        `env:"PUSH_HTTP_URL" envDefault:"http://localhost:23809"`
	PushRequestTimeout            time.Duration `env:"PUSH_REQUEST_TIMEOUT" envDefault:"1s"`
	GRPCAddr                      string        `env:"GRPC_ADDR" envDefault:":9091"`
	PushGRPCAddr                  string        `env:"PUSH_GRPC_ADDR" envDefault:"localhost:24905"`
	BrokerBrokers                 string        `env:"BROKER_BROKERS" envDefault:"localhost:24092"`
	TripEventsTopic               string        `env:"TRIP_EVENTS_TOPIC" envDefault:"trip.events.v1"`
	KafkaPublishTimeout           time.Duration `env:"KAFKA_PUBLISH_TIMEOUT" envDefault:"5s"`
	TripCommandsTopic             string        `env:"TRIP_COMMANDS_TOPIC" envDefault:"trip.commands.v1"`
	TripCommandsDLQTopic          string        `env:"TRIP_COMMANDS_DLQ_TOPIC" envDefault:"trip.commands.v1.dlq"`
	ConsumerGroup                 string        `env:"CONSUMER_GROUP" envDefault:"trip-service"`
	ConsumerMaxParallelPartitions int           `env:"CONSUMER_MAX_PARALLEL_PARTITIONS" envDefault:"4"`
	ConsumerPollRecords           int           `env:"CONSUMER_POLL_RECORDS" envDefault:"100"`
	ConsumerProcessTimeout        time.Duration `env:"CONSUMER_PROCESS_TIMEOUT" envDefault:"5s"`
	ConsumerLagTimeout            time.Duration `env:"CONSUMER_LAG_TIMEOUT" envDefault:"5s"`
}

func NewConfig() (*Config, error) {
	var cfg Config
	if err := env.Parse(&cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	return &cfg, nil
}

func ParseLodLevel(levelStr string) slog.Level {
	switch levelStr {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
