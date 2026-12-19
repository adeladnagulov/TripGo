package kafka

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/adeladnagulov/TripGo/internal/config"
	domaintrip "github.com/adeladnagulov/TripGo/internal/domain/trip"
)

//go:generate mockgen -source ${GOFILE} -destination mocks_test.go -package ${GOPACKAGE}

type recordWriter interface {
	Produce(ctx context.Context, record *kgo.Record) error
	Close()
}

type franzWriter struct {
	client *kgo.Client
}

func (w *franzWriter) Produce(
	ctx context.Context,
	record *kgo.Record,
) error {
	results := w.client.ProduceSync(ctx, record)
	return results.FirstErr()
}

func (w *franzWriter) Close() {
	w.client.Close()
}

type Producer struct {
	writer recordWriter

	topic   string
	timeout time.Duration

	published       metric.Int64Counter
	publishDuration metric.Float64Histogram

	tracer trace.Tracer
}

func NewProducer(
	cfg *config.Config,
	meter metric.Meter,
) (*Producer, error) {
	brokers := strings.Split(cfg.BrokerBrokers, ",")

	for i := range brokers {
		brokers[i] = strings.TrimSpace(brokers[i])
		if brokers[i] == "" {
			return nil, errors.New("empty kafka broker address")
		}
	}

	if cfg.TripEventsTopic == "" {
		return nil, errors.New("trip events topic is required")
	}

	published, err := meter.Int64Counter(
		"tripgo.events.published",
		metric.WithDescription("Published trip events"),
	)
	if err != nil {
		return nil, fmt.Errorf("create events published metric: %w", err)
	}

	duration, err := meter.Float64Histogram(
		"messaging.publish.duration",
		metric.WithDescription("Kafka publish duration"),
		metric.WithUnit("s"),
	)
	if err != nil {
		return nil, fmt.Errorf("create publish duration metric: %w", err)
	}

	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
	)
	if err != nil {
		return nil, fmt.Errorf("create kafka client: %w", err)
	}

	return &Producer{
		writer:          &franzWriter{client: client},
		topic:           cfg.TripEventsTopic,
		timeout:         cfg.KafkaPublishTimeout,
		published:       published,
		publishDuration: duration,
		tracer:          otel.Tracer("tripgo/infra/kafka"),
	}, nil
}

func (p *Producer) Close() {
	p.writer.Close()
}

func (p *Producer) PublishTripCompleted(
	ctx context.Context,
	t *domaintrip.Trip,
) error {
	if t == nil {
		return errors.New("trip is nil")
	}

	if t.FinishedAt == nil || t.FinishedAt.IsZero() {
		return errors.New("completed trip has no finished_at")
	}

	ctx, span := p.tracer.Start(
		ctx,
		"publish",
		trace.WithSpanKind(trace.SpanKindProducer),
		trace.WithAttributes(
			attribute.String("messaging.destination.name", p.topic),
		),
	)
	defer span.End()

	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	start := time.Now()

	result := "error"

	defer func() {
		p.published.Add(
			ctx,
			1,
			metric.WithAttributes(
				attribute.String("event_type", TripCompletedEventType),
				attribute.String("result", result),
			),
		)

		p.publishDuration.Record(
			ctx,
			time.Since(start).Seconds(),
			metric.WithAttributes(
				attribute.String("messaging.destination.name", p.topic),
			),
		)
	}()

	event := TripCompletedEvent{
		EventID:    uuid.NewString(),
		EventType:  TripCompletedEventType,
		TripID:     t.Id.String(),
		UserID:     t.UserId.String(),
		DriverID:   t.DriverId.String(),
		Price:      t.Price,
		StartedAt:  t.StartedAt.UTC(),
		FinishedAt: t.FinishedAt.UTC(),
		OccurredAt: time.Now().UTC(),
	}

	payload, err := json.Marshal(event)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return fmt.Errorf("marshal trip completed event: %w", err)
	}

	record := &kgo.Record{
		Topic: p.topic,
		Key:   []byte(event.TripID),
		Value: payload,
		Headers: []kgo.RecordHeader{
			{
				Key:   "event_type",
				Value: []byte(event.EventType),
			},
			{
				Key:   "event_id",
				Value: []byte(event.EventID),
			},
			{
				Key:   "content-type",
				Value: []byte("application/json"),
			},
		},
	}

	carrier := propagation.MapCarrier{}

	otel.GetTextMapPropagator().Inject(ctx, carrier)

	for key, value := range carrier {
		record.Headers = append(
			record.Headers,
			kgo.RecordHeader{
				Key:   key,
				Value: []byte(value),
			},
		)
	}

	if err := p.writer.Produce(ctx, record); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())

		return fmt.Errorf("publish trip completed event: %w", err)
	}

	result = "ok"
	span.SetStatus(codes.Ok, "")

	return nil
}
