package kafka

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/adeladnagulov/TripGo/internal/config"
	"github.com/adeladnagulov/TripGo/internal/consumer/tripcommands"
)

type CommandConsumerAdapter struct {
	client     *kgo.Client
	admin      *kadm.Client
	group      string
	lagTimeout time.Duration
}

var _ tripcommands.KafkaClient = (*CommandConsumerAdapter)(nil)

func NewCommandConsumer(cfg *config.Config) (*CommandConsumerAdapter, error) {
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

	if cfg.ConsumerGroup == "" {
		return nil, errors.New("consumer group is required")
	}
	if cfg.TripCommandsTopic == "" {
		return nil, errors.New("commands topic is required")
	}
	if cfg.ConsumerLagTimeout <= 0 {
		return nil, errors.New("consumer lag timeout must be positive")
	}

	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ConsumerGroup(cfg.ConsumerGroup),
		kgo.ConsumeTopics(cfg.TripCommandsTopic),
		kgo.DisableAutoCommit(),
		kgo.BlockRebalanceOnPoll(),
	)
	if err != nil {
		return nil, fmt.Errorf("create kafka command consumer: %w", err)
	}

	return &CommandConsumerAdapter{
		client:     client,
		admin:      kadm.NewClient(client),
		group:      cfg.ConsumerGroup,
		lagTimeout: cfg.ConsumerLagTimeout,
	}, nil
}

func (a *CommandConsumerAdapter) PollRecords(
	ctx context.Context,
	maxRecords int,
) ([]tripcommands.Message, error) {
	if a == nil || a.client == nil {
		return nil, errors.New("kafka consumer client is nil")
	}
	if maxRecords <= 0 {
		return nil, errors.New("maxRecords must be positive")
	}

	fetches := a.client.PollRecords(ctx, maxRecords)
	messages := make([]tripcommands.Message, 0, fetches.NumRecords())

	fetches.EachRecord(func(record *kgo.Record) {
		headers := make([]tripcommands.Header, len(record.Headers))
		for i, header := range record.Headers {
			headers[i] = tripcommands.Header{
				Key:   header.Key,
				Value: append([]byte(nil), header.Value...),
			}
		}

		messages = append(messages, tripcommands.Message{
			Topic:     record.Topic,
			Partition: record.Partition,
			Offset:    record.Offset,
			Key:       append([]byte(nil), record.Key...),
			Value:     append([]byte(nil), record.Value...),
			Headers:   headers,
		})
	})

	var fetchErr error
	fetches.EachError(func(topic string, partition int32, err error) {
		fetchErr = errors.Join(fetchErr, fmt.Errorf("fetch %s[%d]: %w", topic, partition, err))
	})
	if fetches.IsClientClosed() && fetchErr == nil {
		fetchErr = errors.New("kafka consumer client is closed")
	}

	return messages, fetchErr
}

func (a *CommandConsumerAdapter) CommitRecords(
	ctx context.Context,
	msgs []tripcommands.Message,
) error {
	if a == nil || a.client == nil {
		return errors.New("kafka consumer client is nil")
	}
	if len(msgs) == 0 {
		return nil
	}

	records := make([]*kgo.Record, len(msgs))
	for i, msg := range msgs {
		records[i] = &kgo.Record{
			Topic:     msg.Topic,
			Partition: msg.Partition,
			Offset:    msg.Offset,
		}
	}

	if err := a.client.CommitRecords(ctx, records...); err != nil {
		return fmt.Errorf("commit kafka records: %w", err)
	}
	return nil
}

func (a *CommandConsumerAdapter) AllowRebalance() {
	if a != nil && a.client != nil {
		a.client.AllowRebalance()
	}
}

func (a *CommandConsumerAdapter) ConsumerLag(ctx context.Context) (int64, error) {
	if a == nil || a.admin == nil {
		return 0, errors.New("kafka admin client is nil")
	}

	lagCtx, cancel := context.WithTimeout(ctx, a.lagTimeout)
	defer cancel()

	groups, err := a.admin.Lag(lagCtx, a.group)
	if err != nil {
		return 0, fmt.Errorf("get consumer group lag: %w", err)
	}

	groupLag, ok := groups[a.group]
	if !ok {
		return 0, nil
	}
	if err := groupLag.Error(); err != nil {
		return 0, fmt.Errorf("calculate consumer group lag: %w", err)
	}

	var total int64
	for _, partitionLag := range groupLag.Lag.Sorted() {
		if partitionLag.Err != nil {
			return 0, fmt.Errorf(
				"calculate consumer lag for %s[%d]: %w",
				partitionLag.Topic,
				partitionLag.Partition,
				partitionLag.Err,
			)
		}
		if partitionLag.Lag > 0 {
			total += partitionLag.Lag
		}
	}

	return total, nil
}

func (a *CommandConsumerAdapter) Close() {
	if a != nil && a.client != nil {
		a.client.CloseAllowingRebalance()
	}
}
