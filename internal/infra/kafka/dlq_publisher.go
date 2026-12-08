package kafka

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/adeladnagulov/TripGo/internal/config"
	"github.com/adeladnagulov/TripGo/internal/consumer/tripcommands"
)

type DLQPublisher struct {
	writer  dlqRecordWriter
	topic   string
	timeout time.Duration
}

type dlqRecordWriter interface {
	Produce(ctx context.Context, record *kgo.Record) error
	Close()
}

type franzDLQRecordWriter struct {
	client *kgo.Client
}

func (w *franzDLQRecordWriter) Close() {
	w.client.Close()
}

func (w *franzDLQRecordWriter) Produce(
	ctx context.Context,
	record *kgo.Record,
) error {
	return w.client.ProduceSync(ctx, record).FirstErr()
}

var _ tripcommands.DLQPublisher = (*DLQPublisher)(nil)

func NewDLQPublisher(cfg *config.Config) (*DLQPublisher, error) {
	if cfg == nil {
		return nil, errors.New("config is required")
	}

	brokers := strings.Split(cfg.BrokerBrokers, ",")

	for i := range brokers {
		brokers[i] = strings.TrimSpace(brokers[i])
		if brokers[i] == "" {
			return nil, errors.New("empty kafka broker address")
		}
	}

	if cfg.TripCommandsDLQTopic == "" {
		return nil, errors.New("DLQ topic is required")
	}

	if cfg.KafkaPublishTimeout <= 0 {
		return nil, errors.New("kafka publish timeout must be positive")
	}

	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ProduceRequestTimeout(cfg.KafkaPublishTimeout),
	)
	if err != nil {
		return nil, fmt.Errorf("create DLQ kafka client: %w", err)
	}

	return &DLQPublisher{
		writer:  &franzDLQRecordWriter{client: client},
		topic:   cfg.TripCommandsDLQTopic,
		timeout: cfg.KafkaPublishTimeout,
	}, nil
}

func (p *DLQPublisher) Close() {
	if p.writer != nil {
		p.writer.Close()
	}
}

func (p *DLQPublisher) Publish(
	ctx context.Context,
	msg tripcommands.Message,
	reason string,
	cause error,
) error {
	if cause == nil {
		return errors.New("DLQ publish cause is nil")
	}

	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	headers := make([]kgo.RecordHeader, 0, len(msg.Headers)+6)

	for _, h := range msg.Headers {
		headers = append(headers, kgo.RecordHeader{
			Key:   h.Key,
			Value: bytes.Clone(h.Value),
		})
	}

	headers = append(headers,
		kgo.RecordHeader{
			Key:   "dlq.reason",
			Value: []byte(reason),
		},
		kgo.RecordHeader{
			Key:   "dlq.error",
			Value: []byte(cause.Error()),
		},
		kgo.RecordHeader{
			Key:   "dlq.original_topic",
			Value: []byte(msg.Topic),
		},
		kgo.RecordHeader{
			Key:   "dlq.original_partition",
			Value: []byte(strconv.FormatInt(int64(msg.Partition), 10)),
		},
		kgo.RecordHeader{
			Key:   "dlq.original_offset",
			Value: []byte(strconv.FormatInt(msg.Offset, 10)),
		},
		kgo.RecordHeader{
			Key:   "dlq.occurred_at",
			Value: []byte(time.Now().UTC().Format(time.RFC3339)),
		},
	)

	record := &kgo.Record{
		Topic:   p.topic,
		Key:     bytes.Clone(msg.Key),
		Value:   bytes.Clone(msg.Value),
		Headers: headers,
	}

	if err := p.writer.Produce(ctx, record); err != nil {
		return fmt.Errorf("publish message to DLQ: %w", err)
	}

	return nil
}
