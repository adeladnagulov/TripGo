package kafka

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/adeladnagulov/TripGo/internal/consumer/tripcommands"
)

type captureDLQWriter struct {
	mu      sync.Mutex
	records []*kgo.Record
	err     error
}

func (w *captureDLQWriter) Produce(
	ctx context.Context,
	record *kgo.Record,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if w.err != nil {
		return w.err
	}

	cloned := cloneRecord(record)

	w.mu.Lock()
	defer w.mu.Unlock()

	w.records = append(w.records, cloned)
	return nil
}

func (w *captureDLQWriter) Close() {}

func (w *captureDLQWriter) Records() []*kgo.Record {
	w.mu.Lock()
	defer w.mu.Unlock()

	result := make([]*kgo.Record, len(w.records))
	for i, record := range w.records {
		result[i] = cloneRecord(record)
	}

	return result
}

func cloneRecord(record *kgo.Record) *kgo.Record {
	cloned := *record
	cloned.Key = bytes.Clone(record.Key)
	cloned.Value = bytes.Clone(record.Value)

	cloned.Headers = make([]kgo.RecordHeader, len(record.Headers))
	for i, header := range record.Headers {
		cloned.Headers[i] = kgo.RecordHeader{
			Key:   header.Key,
			Value: bytes.Clone(header.Value),
		}
	}

	return &cloned
}

func findHeader(record *kgo.Record, key string) ([]byte, bool) {
	for _, header := range record.Headers {
		if header.Key == key {
			return header.Value, true
		}
	}

	return nil, false
}

func TestDLQPublisher_Publish_PreservesMessageAndAddsHeaders(t *testing.T) {
	writer := &captureDLQWriter{}

	publisher := &DLQPublisher{
		writer:  writer,
		topic:   "trip.commands.v1.dlq",
		timeout: time.Second,
	}

	original := tripcommands.Message{
		Topic:     "trip.commands.v1",
		Partition: 2,
		Offset:    42,
		Key:       []byte("driver-123"),
		Value:     []byte(`{"invalid": json}`),
		Headers: []tripcommands.Header{
			{
				Key:   "content-type",
				Value: []byte("application/json"),
			},
			{
				Key:   "x-original",
				Value: []byte("preserved"),
			},
		},
	}

	cause := errors.New("invalid JSON")

	err := publisher.Publish(
		context.Background(),
		original,
		"decode_error",
		cause,
	)
	if err != nil {
		t.Fatalf("Publish() error = %v", err)
	}

	records := writer.Records()
	if len(records) != 1 {
		t.Fatalf("expected 1 DLQ record, got %d", len(records))
	}

	got := records[0]

	if got.Topic != "trip.commands.v1.dlq" {
		t.Errorf("wrong topic: %s", got.Topic)
	}

	if !bytes.Equal(got.Key, original.Key) {
		t.Error("original Kafka key was changed")
	}

	if !bytes.Equal(got.Value, original.Value) {
		t.Error("original message body was changed")
	}

	if len(got.Headers) != len(original.Headers)+6 {
		t.Fatalf(
			"expected %d headers, got %d",
			len(original.Headers)+6,
			len(got.Headers),
		)
	}

	for i, header := range original.Headers {
		if got.Headers[i].Key != header.Key {
			t.Errorf("original header %d key was changed", i)
		}

		if !bytes.Equal(got.Headers[i].Value, header.Value) {
			t.Errorf("original header %d value was changed", i)
		}
	}

	expectedHeaders := map[string]string{
		"dlq.reason":             "decode_error",
		"dlq.error":              "invalid JSON",
		"dlq.original_topic":     "trip.commands.v1",
		"dlq.original_partition": "2",
		"dlq.original_offset":    "42",
	}

	for key, expected := range expectedHeaders {
		value, ok := findHeader(got, key)
		if !ok {
			t.Errorf("missing header %q", key)
			continue
		}

		if string(value) != expected {
			t.Errorf(
				"header %q = %q, want %q",
				key,
				string(value),
				expected,
			)
		}
	}

	occurredAt, ok := findHeader(got, "dlq.occurred_at")
	if !ok {
		t.Fatal("missing dlq.occurred_at header")
	}

	parsedTime, err := time.Parse(time.RFC3339Nano, string(occurredAt))
	if err != nil {
		t.Fatalf("invalid occurred_at: %v", err)
	}

	_, offset := parsedTime.Zone()
	if offset != 0 {
		t.Error("occurred_at must be UTC")
	}
}

func TestDLQPublisher_Publish_ReturnsBrokerError(t *testing.T) {
	expectedErr := errors.New("broker unavailable")

	writer := &captureDLQWriter{
		err: expectedErr,
	}

	publisher := &DLQPublisher{
		writer:  writer,
		topic:   "trip.commands.v1.dlq",
		timeout: time.Second,
	}

	msg := tripcommands.Message{
		Topic: "trip.commands.v1",
		Key:   []byte("driver-123"),
		Value: []byte(`{}`),
	}

	err := publisher.Publish(
		context.Background(),
		msg,
		"validation_error",
		errors.New("invalid command"),
	)

	if err == nil {
		t.Fatal("expected publish error")
	}

	if !errors.Is(err, expectedErr) {
		t.Errorf("expected wrapped broker error, got %v", err)
	}
}
