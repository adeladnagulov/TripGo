package kafka

import (
	"context"
	"errors"
	"fmt"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/adeladnagulov/TripGo/internal/consumer/tripcommands"
)

type consumerLagReader interface {
	ConsumerLag(ctx context.Context) (int64, error)
}

type CommandMetrics struct {
	consumed metric.Int64Counter
}

var _ tripcommands.Metrics = (*CommandMetrics)(nil)

func NewCommandMetrics(
	meter metric.Meter,
	lagReader consumerLagReader,
) (*CommandMetrics, error) {
	if meter == nil {
		return nil, errors.New("meter is required")
	}
	if lagReader == nil {
		return nil, errors.New("consumer lag reader is required")
	}

	consumed, err := meter.Int64Counter(
		"tripgo.commands.consumed",
		metric.WithDescription("Consumed trip commands by processing result"),
	)
	if err != nil {
		return nil, fmt.Errorf("create commands consumed metric: %w", err)
	}

	_, err = meter.Int64ObservableGauge(
		"tripgo.consumer.lag",
		metric.WithDescription("Total Kafka consumer group lag in records"),
		metric.WithUnit("{record}"),
		metric.WithInt64Callback(func(ctx context.Context, observer metric.Int64Observer) error {
			lag, err := lagReader.ConsumerLag(ctx)
			if err != nil {
				return err
			}
			observer.Observe(lag)
			return nil
		}),
	)
	if err != nil {
		return nil, fmt.Errorf("create consumer lag metric: %w", err)
	}

	return &CommandMetrics{consumed: consumed}, nil
}

func (m *CommandMetrics) RecordConsumed(result string) {
	m.consumed.Add(
		context.Background(),
		1,
		metric.WithAttributes(attribute.String("result", result)),
	)
}
