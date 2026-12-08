package kafka

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/sdk/metric"
	"go.uber.org/mock/gomock"

	domaintrip "github.com/adeladnagulov/TripGo/internal/domain/trip"
)

func newTestProducer(t *testing.T, writer recordWriter) *Producer {
	t.Helper()

	mp := metric.NewMeterProvider()
	meter := mp.Meter("test-tripgo")

	published, err := meter.Int64Counter("tripgo.events.published")
	require.NoError(t, err)

	duration, err := meter.Float64Histogram("messaging.publish.duration")
	require.NoError(t, err)

	return &Producer{
		writer:          writer,
		topic:           "trip.events.v1",
		timeout:         time.Second,
		published:       published,
		publishDuration: duration,
		tracer:          otel.Tracer("test-tracer"),
	}
}

func TestProducer_PublishTripCompleted(t *testing.T) {
	ctx := context.Background()
	tripID := uuid.New()
	userID := uuid.New()
	driverID := uuid.New()
	now := time.Now().UTC()
	finishedAt := now.Add(1 * time.Hour)

	validTrip := &domaintrip.Trip{
		Id:         tripID,
		UserId:     userID,
		DriverId:   driverID,
		Price:      1500,
		StartedAt:  now,
		FinishedAt: &finishedAt,
	}

	t.Run("error: nil trip", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockWriter := NewMockrecordWriter(ctrl)
		producer := newTestProducer(t, mockWriter)

		err := producer.PublishTripCompleted(ctx, nil)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "trip is nil")
	})

	t.Run("error: zero finished_at", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockWriter := NewMockrecordWriter(ctrl)
		producer := newTestProducer(t, mockWriter)

		badTrip := &domaintrip.Trip{Id: tripID, FinishedAt: nil}
		err := producer.PublishTripCompleted(ctx, badTrip)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "no finished_at")
	})

	t.Run("success: correct record format (key, headers, body)", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockWriter := NewMockrecordWriter(ctrl)
		producer := newTestProducer(t, mockWriter)

		mockWriter.EXPECT().Produce(gomock.Any(), gomock.Any()).DoAndReturn(
			func(ctx context.Context, record *kgo.Record) error {
				assert.Equal(t, "trip.events.v1", record.Topic)

				assert.Equal(t, tripID.String(), string(record.Key), "ключ должен быть равен trip_id")

				require.Len(t, record.Headers, 3)
				headers := make(map[string]string)
				for _, h := range record.Headers {
					headers[h.Key] = string(h.Value)
				}
				assert.Equal(t, "trip.completed", headers["event_type"])
				assert.Equal(t, "application/json", headers["content-type"])

				_, err := uuid.Parse(headers["event_id"])
				assert.NoError(t, err, "event_id в заголовке должен быть валидным UUID")

				var event TripCompletedEvent
				err = json.Unmarshal(record.Value, &event)
				require.NoError(t, err, "тело сообщения должно быть валидным JSON")

				assert.Equal(t, headers["event_id"], event.EventID, "event_id в header и body должны совпадать")

				assert.Equal(t, tripID.String(), event.TripID)
				assert.Equal(t, userID.String(), event.UserID)
				assert.Equal(t, driverID.String(), event.DriverID)
				assert.Equal(t, int64(1500), event.Price)

				return nil
			},
		).Times(1)

		err := producer.PublishTripCompleted(ctx, validTrip)

		require.NoError(t, err)
	})

	t.Run("error: writer fails (kafka down)", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockWriter := NewMockrecordWriter(ctrl)
		producer := newTestProducer(t, mockWriter)

		mockWriter.EXPECT().Produce(gomock.Any(), gomock.Any()).Return(errors.New("connection refused"))

		err := producer.PublishTripCompleted(ctx, validTrip)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "publish trip completed event")
	})
}
