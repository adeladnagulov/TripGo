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

	"github.com/adeladnagulov/TripGo/internal/usecase/trip/createcommand"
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
		msgs, pollErr := c.client.PollRecords(ctx, c.maxPollRecords)

		if ctx.Err() != nil {
			c.client.AllowRebalance()
			c.logger.Info("consumer loop stopped: context canceled")
			return nil
		}

		if len(msgs) == 0 {
			c.client.AllowRebalance()

			if pollErr != nil {
				c.logger.Error("poll records failed", "error", pollErr)
				select {
				case <-ctx.Done():
					return nil
				case <-time.After(time.Second):
					continue
				}
			}

			continue
		}

		if pollErr != nil {
			c.logger.Warn(
				"poll returned records together with partition fetch errors; processing available records",
				"error", pollErr,
				"records", len(msgs),
			)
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
					errChan <- fmt.Errorf("process partition %d: %w", pID, err)
				}
			}(partID, partMsgs)
		}

		wg.Wait()
		close(errChan)

		c.client.AllowRebalance()

		var processingErr error
		for err := range errChan {
			processingErr = errors.Join(processingErr, err)
		}
		if processingErr != nil {
			c.logger.Error(
				"critical error in partition processing, stopping consumer",
				"error", processingErr,
			)
			return processingErr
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
		result, handleErr := c.handler.Handle(msgCtx, msg.Value)
		cancel()

		var metricValue string
		if handleErr != nil {
			reason := "processing_error"
			var procErr *ProcessingError
			if errors.As(handleErr, &procErr) {
				reason = procErr.Reason
			}

			if err := c.publishToDLQ(ctx, msg, reason, handleErr); err != nil {
				return fmt.Errorf("publish failed message to DLQ: %w", err)
			}

			c.logger.Info("message sent to DLQ successfully",
				"partition", partitionID,
				"offset", msg.Offset,
				"reason", reason,
			)
			metricValue = "dlq"
		} else {
			switch result {
			case createcommand.ResultCreated:
				metricValue = "ok"
			case createcommand.ResultDuplicate:
				metricValue = "duplicate"
			default:
				unknownResultErr := fmt.Errorf("unknown command handler result: %q", result)
				if err := c.publishToDLQ(ctx, msg, "unknown_result", unknownResultErr); err != nil {
					return fmt.Errorf("publish unknown-result message to DLQ: %w", err)
				}
				metricValue = "dlq"
			}
		}

		results = append(results, processResult{msg: msg, metric: metricValue})
	}

	if len(results) > 0 {
		msgsToCommit := make([]Message, len(results))
		for i, result := range results {
			msgsToCommit[i] = result.msg
		}

		commitCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.processTimeout)
		err := c.client.CommitRecords(commitCtx, msgsToCommit)
		cancel()
		if err != nil {
			return fmt.Errorf("commit records failed: %w", err)
		}

		for _, result := range results {
			c.metrics.RecordConsumed(result.metric)
		}
	}

	return nil
}

func (c *Consumer) publishToDLQ(
	ctx context.Context,
	msg Message,
	reason string,
	cause error,
) error {
	dlqCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.processTimeout)
	defer cancel()

	return c.dlq.Publish(dlqCtx, msg, reason, cause)
}
