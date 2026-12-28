package kafka

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/adeladnagulov/TripGo/internal/consumer/tripcommands"
	"github.com/adeladnagulov/TripGo/internal/domain/trip"
	"github.com/adeladnagulov/TripGo/internal/usecase/trip/createcommand"
)

const (
	TopicCommands    = "trip.commands.v1"
	TopicCommandsDLQ = "trip.commands.v1.dlq"

	HeaderContentType      = "content-type"
	HeaderContentTypeValue = "application/json"
)

type fakeKafkaClient struct {
	mu sync.Mutex

	messages  []tripcommands.Message
	delivered bool
	cancel    context.CancelFunc

	commits [][]tripcommands.Message
}

func (f *fakeKafkaClient) PollRecords(
	ctx context.Context,
	maxRecords int,
) ([]tripcommands.Message, error) {
	f.mu.Lock()

	if !f.delivered {
		f.delivered = true
		messages := append([]tripcommands.Message(nil), f.messages...)
		f.mu.Unlock()
		return messages, nil
	}

	f.mu.Unlock()

	<-ctx.Done()
	return nil, ctx.Err()
}

func (f *fakeKafkaClient) CommitRecords(
	ctx context.Context,
	msgs []tripcommands.Message,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	committed := append([]tripcommands.Message(nil), msgs...)
	f.commits = append(f.commits, committed)

	return nil
}

func (f *fakeKafkaClient) AllowRebalance() {
	if f.cancel != nil {
		f.cancel()
	}
}

func (f *fakeKafkaClient) CommittedRecords() [][]tripcommands.Message {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.commits
}

type fakeCommandExecutor struct {
	mu    sync.Mutex
	calls int
}

func (f *fakeCommandExecutor) Execute(
	ctx context.Context,
	commandID uuid.UUID,
	data trip.TripData,
) (createcommand.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls++

	return createcommand.ResultCreated, nil
}

func (f *fakeCommandExecutor) Calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.calls
}

type fakeConsumerMetrics struct {
	mu     sync.Mutex
	counts map[string]int
}

func newFakeConsumerMetrics() *fakeConsumerMetrics {
	return &fakeConsumerMetrics{
		counts: make(map[string]int),
	}
}

func (m *fakeConsumerMetrics) RecordConsumed(result string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.counts[result]++
}

func (m *fakeConsumerMetrics) Count(result string) int {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.counts[result]
}

func TestConsumer_InvalidMessageSentToDLQAndNextMessageProcessed(t *testing.T) {
	writer := &captureDLQWriter{}

	dlqPublisher := &DLQPublisher{
		writer:  writer,
		topic:   TopicCommandsDLQ,
		timeout: time.Second,
	}

	executor := &fakeCommandExecutor{}
	handler := tripcommands.NewHandler(executor)

	metrics := newFakeConsumerMetrics()

	logger := slog.New(
		slog.NewTextHandler(io.Discard, nil),
	)

	userID := "5cb72c04-7650-45c9-a79b-bcdba0631e0c"
	driverID := "8860b315-ec86-42eb-a17c-7c163d721ff5"

	brokenMessage := tripcommands.Message{
		Topic:     TopicCommands,
		Partition: 2,
		Offset:    10,
		Key:       []byte(driverID),
		Value:     []byte(`{"command_id":`),
		Headers: []tripcommands.Header{
			{
				Key:   HeaderContentType,
				Value: []byte("application/json"),
			},
		},
	}

	validMessage := tripcommands.Message{
		Topic:     TopicCommands,
		Partition: 2,
		Offset:    11,
		Key:       []byte(driverID),
		Value: []byte(`{
			"command_id": "3a7c1e55-2f90-4b6d-9a11-6d4e0f2b8c73",
			"user_id": "` + userID + `",
			"driver_id": "` + driverID + `",
			"start_point": {
				"latitude": 59.9398,
				"longitude": 30.3146
			},
			"end_point": {
				"latitude": 59.9290,
				"longitude": 30.3626
			},
			"price": 1450,
			"issued_at": "2026-08-24T12:00:00Z"
		}`),
		Headers: []tripcommands.Header{
			{
				Key:   HeaderContentType,
				Value: []byte("application/json"),
			},
		},
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	kafkaClient := &fakeKafkaClient{
		messages: []tripcommands.Message{
			brokenMessage,
			validMessage,
		},
		cancel: cancel,
	}

	consumer, err := tripcommands.NewConsumer(
		kafkaClient,
		handler,
		dlqPublisher,
		metrics,
		logger,
		2,
		time.Second, 100,
	)
	if err != nil {
		t.Fatalf("NewConsumer() error = %v", err)
	}

	runErr := consumer.Run(ctx)

	if runErr != nil {
		t.Fatalf("Consumer.Run() error = %v", runErr)
	}

	dlqRecords := writer.Records()

	if len(dlqRecords) != 1 {
		t.Fatalf("expected 1 DLQ message, got %d", len(dlqRecords))
	}

	dlqRecord := dlqRecords[0]

	if dlqRecord.Topic != TopicCommandsDLQ {
		t.Errorf("wrong DLQ topic: %s", dlqRecord.Topic)
	}

	if string(dlqRecord.Key) != string(brokenMessage.Key) {
		t.Error("original key was changed")
	}

	if string(dlqRecord.Value) != string(brokenMessage.Value) {
		t.Error("original value was changed")
	}

	contentType, ok := findHeader(dlqRecord, HeaderContentType)
	if !ok || string(contentType) != "application/json" {
		t.Error("original content-type header was not preserved")
	}

	expectedHeaders := map[string]string{
		"dlq.reason":             "decode_error",
		"dlq.original_topic":     TopicCommands,
		"dlq.original_partition": "2",
		"dlq.original_offset":    "10",
	}

	for key, expected := range expectedHeaders {
		value, ok := findHeader(dlqRecord, key)
		if !ok {
			t.Errorf("missing DLQ header: %s", key)
			continue
		}

		if string(value) != expected {
			t.Errorf(
				"header %s = %q, want %q",
				key,
				string(value),
				expected,
			)
		}
	}

	dlqError, ok := findHeader(dlqRecord, "dlq.error")
	if !ok || len(dlqError) == 0 {
		t.Error("dlq.error header is empty")
	}

	occurredAt, ok := findHeader(dlqRecord, "dlq.occurred_at")
	if !ok {
		t.Fatal("missing dlq.occurred_at")
	}

	parsedTime, err := time.Parse(time.RFC3339Nano, string(occurredAt))
	if err != nil {
		t.Fatalf("invalid dlq.occurred_at: %v", err)
	}

	_, offset := parsedTime.Zone()
	if offset != 0 {
		t.Error("dlq.occurred_at must be UTC")
	}

	if got := executor.Calls(); got != 1 {
		t.Errorf("expected 1 successful command execution, got %d", got)
	}

	commits := kafkaClient.CommittedRecords()

	if len(commits) != 1 {
		t.Fatalf("expected 1 commit operation, got %d", len(commits))
	}

	if len(commits[0]) != 2 {
		t.Fatalf("expected 2 committed records, got %d", len(commits[0]))
	}

	if commits[0][0].Offset != 10 || commits[0][1].Offset != 11 {
		t.Errorf("unexpected committed offsets: %+v", commits[0])
	}

	if got := metrics.Count("dlq"); got != 1 {
		t.Errorf("expected dlq metric = 1, got %d", got)
	}

	if got := metrics.Count("ok"); got != 1 {
		t.Errorf("expected ok metric = 1, got %d", got)
	}
}

func TestConsumer_DLQFailureDoesNotCommitOrProcessNextMessage(t *testing.T) {
	writer := &captureDLQWriter{err: errors.New("broker unavailable")}
	dlqPublisher := &DLQPublisher{
		writer:  writer,
		topic:   TopicCommandsDLQ,
		timeout: time.Second,
	}

	executor := &fakeCommandExecutor{}
	handler := tripcommands.NewHandler(executor)
	metrics := newFakeConsumerMetrics()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	userID := "5cb72c04-7650-45c9-a79b-bcdba0631e0c"
	driverID := "8860b315-ec86-42eb-a17c-7c163d721ff5"
	bad := tripcommands.Message{
		Topic:     TopicCommands,
		Partition: 1,
		Offset:    20,
		Key:       []byte(driverID),
		Value:     []byte(`{"command_id":`),
	}
	good := tripcommands.Message{
		Topic:     TopicCommands,
		Partition: 1,
		Offset:    21,
		Key:       []byte(driverID),
		Value: []byte(`{
			"command_id": "3a7c1e55-2f90-4b6d-9a11-6d4e0f2b8c73",
			"user_id": "` + userID + `",
			"driver_id": "` + driverID + `",
			"start_point": {"latitude": 59.9398, "longitude": 30.3146},
			"end_point": {"latitude": 59.9290, "longitude": 30.3626},
			"price": 1450,
			"issued_at": "2026-08-24T12:00:00Z"
		}`),
	}

	kafkaClient := &fakeKafkaClient{
		messages: []tripcommands.Message{bad, good},
	}
	consumer, err := tripcommands.NewConsumer(
		kafkaClient,
		handler,
		dlqPublisher,
		metrics,
		logger,
		1,
		time.Second,
		100,
	)
	if err != nil {
		t.Fatalf("NewConsumer() error = %v", err)
	}

	runErr := consumer.Run(context.Background())
	if runErr == nil {
		t.Fatal("expected consumer to stop when DLQ publish fails")
	}
	if !errors.Is(runErr, writer.err) {
		t.Errorf("consumer error %v does not wrap DLQ error %v", runErr, writer.err)
	}
	if got := executor.Calls(); got != 0 {
		t.Errorf("the following valid message must not be processed, got %d calls", got)
	}
	if got := len(kafkaClient.CommittedRecords()); got != 0 {
		t.Errorf("offsets must not be committed after DLQ failure, got %d commits", got)
	}
	if got := len(writer.Records()); got != 0 {
		t.Errorf("failed DLQ publish must not save a record, got %d", got)
	}
}
