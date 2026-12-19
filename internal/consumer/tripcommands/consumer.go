package tripcommands

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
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

func (c *Consumer) processPartition(
	ctx context.Context,
	partitionID int32,
	msgs []Message,
) error {
	sort.Slice(msgs, func(i, j int) bool {
		return msgs[i].Offset < msgs[j].Offset
	})

	var results []processResult

	for _, msg := range msgs {
		if ctx.Err() != nil {
			c.logger.Info(
				"context canceled, stopping partition processing",
				"partition", partitionID,
			)
			break
		}

		metricValue, err := c.processMessage(
			ctx,
			partitionID,
			msg,
		)
		if err != nil {
			return fmt.Errorf(
				"process message partition=%d offset=%d: %w",
				partitionID,
				msg.Offset,
				err,
			)
		}

		results = append(
			results,
			processResult{
				msg:    msg,
				metric: metricValue,
			},
		)
	}

	if len(results) == 0 {
		return nil
	}

	msgsToCommit := make([]Message, len(results))

	for i, result := range results {
		msgsToCommit[i] = result.msg
	}

	commitCtx, cancel := context.WithTimeout(
		context.WithoutCancel(ctx),
		c.processTimeout,
	)
	defer cancel()

	if err := c.client.CommitRecords(
		commitCtx,
		msgsToCommit,
	); err != nil {
		return fmt.Errorf("commit records failed: %w", err)
	}

	for _, result := range results {
		c.metrics.RecordConsumed(result.metric)
	}

	return nil
}

func (c *Consumer) processMessage(
	parentCtx context.Context,
	partitionID int32,
	msg Message,
) (string, error) {
	msgCtx, cancel := context.WithTimeout(
		context.WithoutCancel(parentCtx),
		c.processTimeout,
	)
	defer cancel()

	carrier := propagation.MapCarrier{}

	for _, header := range msg.Headers {
		carrier.Set(
			strings.ToLower(header.Key),
			string(header.Value),
		)
	}

	msgCtx = otel.GetTextMapPropagator().Extract(
		msgCtx,
		carrier,
	)

	msgCtx, span := otel.Tracer(
		"tripgo/consumer/kafka",
	).Start(
		msgCtx,
		"process command",
		trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(
			attribute.String(
				"messaging.destination.name",
				msg.Topic,
			),
			attribute.Int(
				"messaging.kafka.partition",
				int(msg.Partition),
			),
			attribute.Int64(
				"messaging.kafka.offset",
				msg.Offset,
			),
		),
	)
	defer span.End()

	result, err := c.handler.Handle(msgCtx, msg.Value)

	if err != nil {
		span.RecordError(err)

		reason := "processing_error"

		var procErr *ProcessingError
		if errors.As(err, &procErr) {
			reason = procErr.Reason
		}

		dlqErr := c.dlq.Publish(
			msgCtx,
			msg,
			reason,
			err,
		)

		if dlqErr != nil {
			span.RecordError(dlqErr)
			span.SetStatus(codes.Error, dlqErr.Error())

			return "", fmt.Errorf(
				"dlq publish failed: %w",
				dlqErr,
			)
		}

		span.SetStatus(
			codes.Error,
			"message sent to DLQ",
		)

		c.logger.InfoContext(
			msgCtx,
			"message sent to DLQ successfully",
			"partition", partitionID,
			"offset", msg.Offset,
			"reason", reason,
		)

		return "dlq", nil
	}

	switch result {
	case createcommand.ResultCreated:
		span.SetStatus(codes.Ok, "")
		return "ok", nil

	case createcommand.ResultDuplicate:
		span.SetStatus(codes.Ok, "")
		return "duplicate", nil

	default:
		unknownErr := fmt.Errorf(
			"unknown handler result: %v",
			result,
		)

		span.RecordError(unknownErr)

		dlqErr := c.dlq.Publish(
			msgCtx,
			msg,
			"unknown_result",
			unknownErr,
		)

		if dlqErr != nil {
			span.RecordError(dlqErr)
			span.SetStatus(codes.Error, dlqErr.Error())

			return "", fmt.Errorf(
				"dlq publish failed for unknown result: %w",
				dlqErr,
			)
		}

		span.SetStatus(
			codes.Error,
			"unknown result sent to DLQ",
		)

		return "dlq", nil
	}
}
