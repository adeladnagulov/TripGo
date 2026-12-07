package tripcommands

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"time"

	"golang.org/x/sync/semaphore"

	"github.com/adeladnagulov/TripGo/internal/usecase/trip/create_command"
)

type Header struct {
	Key   string
	Value []byte
}

type Message struct {
	Topic     string
	Partition int32
	Offset    int64
	Key       []byte
	Value     []byte
	Headers   []Header
}

type KafkaClient interface {
	PollRecords(ctx context.Context, maxRecords int) ([]Message, error)
	CommitRecords(ctx context.Context, msgs []Message) error
	AllowRebalance()
}

type DLQPublisher interface {
	Publish(ctx context.Context, msg Message, reason string, err error) error
}

type Metrics interface {
	RecordConsumed(result string)
}

type processResult struct {
	msg    Message
	metric string
}

type Consumer struct {
	client         KafkaClient
	handler        *Handler
	dlq            DLQPublisher
	metrics        Metrics
	logger         *slog.Logger
	partitionSem   *semaphore.Weighted
	processTimeout time.Duration
	maxPollRecords int
}

func NewConsumer(
	client KafkaClient,
	handler *Handler,
	dlq DLQPublisher,
	metrics Metrics,
	logger *slog.Logger,
	maxConcurrentPartitions int64,
	processTimeout time.Duration,
	maxPollRecords int,
) (*Consumer, error) {
	if maxConcurrentPartitions <= 0 {
		return nil, errors.New("maxConcurrentPartitions must be > 0")
	}
	if processTimeout <= 0 {
		processTimeout = 30 * time.Second
	}
	if maxPollRecords <= 0 {
		return nil, errors.New("maxPollRecords must be > 0")
	}

	return &Consumer{
		client:         client,
		handler:        handler,
		dlq:            dlq,
		metrics:        metrics,
		logger:         logger,
		partitionSem:   semaphore.NewWeighted(maxConcurrentPartitions),
		processTimeout: processTimeout,
		maxPollRecords: maxPollRecords,
	}, nil
}

func (c *Consumer) Run(ctx context.Context) error {
	for {
		msgs, err := c.client.PollRecords(ctx, c.maxPollRecords)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				c.logger.Info("consumer loop stopped: context canceled")
				return nil
			}
			c.logger.Error("poll records failed", "error", err)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(1 * time.Second):
				continue
			}
		}

		if len(msgs) == 0 {
			continue
		}

		partitions := make(map[int32][]Message)
		for _, msg := range msgs {
			partitions[msg.Partition] = append(partitions[msg.Partition], msg)
		}

		var wg sync.WaitGroup
		errChan := make(chan error, len(partitions))

		for partID, partMsgs := range partitions {
			if err := c.partitionSem.Acquire(ctx, 1); err != nil {
				c.logger.Info("stopping partition distribution due to context cancellation")
				break
			}

			wg.Add(1)
			go func(pID int32, pMsgs []Message) {
				defer wg.Done()
				defer c.partitionSem.Release(1)

				if err := c.processPartition(ctx, pID, pMsgs); err != nil {
					errChan <- err
				}
			}(partID, partMsgs)
		}

		wg.Wait()

		c.client.AllowRebalance()

		select {
		case err := <-errChan:
			c.logger.Error("critical error in partition processing, stopping consumer", "error", err)
			return err
		default:
			// Ошибок нет, продолжаем цикл
		}
	}
}

func (c *Consumer) processPartition(ctx context.Context, partitionID int32, msgs []Message) error {
	sort.Slice(msgs, func(i, j int) bool {
		return msgs[i].Offset < msgs[j].Offset
	})

	var results []processResult

	for _, msg := range msgs {
		if ctx.Err() != nil {
			c.logger.Info("context canceled, stopping partition processing to allow graceful shutdown")
			break
		}

		msgCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.processTimeout)

		result, err := c.handler.Handle(msgCtx, msg.Value)

		var metricValue string

		if err != nil {
			reason := "processing_error"
			var procErr *ProcessingError
			if errors.As(err, &procErr) {
				reason = procErr.Reason
			}

			dlqErr := c.dlq.Publish(msgCtx, msg, reason, err)
			if dlqErr != nil {
				cancel()
				return fmt.Errorf("dlq publish failed: %w", dlqErr)
			}

			c.logger.Info("message sent to DLQ successfully",
				"partition", partitionID,
				"offset", msg.Offset,
				"reason", reason,
			)
			metricValue = "dlq"
		} else {
			switch result {
			case create_command.ResultCreated:
				metricValue = "ok"
			case create_command.ResultDuplicate:
				metricValue = "duplicate"
			default:
				dlqErr := c.dlq.Publish(msgCtx, msg, "unknown_result", fmt.Errorf("unknown result: %v", result))
				if dlqErr != nil {
					cancel()
					return fmt.Errorf("dlq publish failed for unknown result: %w", dlqErr)
				}
				metricValue = "dlq"
			}
		}

		cancel()

		results = append(results, processResult{msg: msg, metric: metricValue})
	}

	if len(results) > 0 {
		msgsToCommit := make([]Message, len(results))
		for i, r := range results {
			msgsToCommit[i] = r.msg
		}

		commitCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.processTimeout)
		err := c.client.CommitRecords(commitCtx, msgsToCommit)
		cancel()

		if err != nil {
			return fmt.Errorf("commit records failed: %w", err)
		}

		for _, r := range results {
			c.metrics.RecordConsumed(r.metric)
		}
	}

	return nil
}
