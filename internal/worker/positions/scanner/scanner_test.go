package scanner

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/metric/noop"
	gomock "go.uber.org/mock/gomock"

	domain "github.com/adeladnagulov/TripGo/internal/domain/trip"
	currentlyinqueue "github.com/adeladnagulov/TripGo/internal/worker/positions/currently_in_queue"
	"github.com/adeladnagulov/TripGo/internal/worker/positions/metrics"
	"github.com/adeladnagulov/TripGo/internal/worker/positions/mocks"
	workerpool "github.com/adeladnagulov/TripGo/internal/worker/positions/worker_pool"
)

func TestScanner_Deduplication(t *testing.T) {
	ctrl := gomock.NewController(t)

	mockGetter := mocks.NewMockStaleTripsGetter(ctrl)
	mockGateway := mocks.NewMockGateway(ctrl)

	inQueue := currentlyinqueue.NewInQueue()
	logger := slog.Default()

	meter := noop.NewMeterProvider().Meter("test")

	poolMetrics, err := metrics.NewPoolMetrics(meter, func() int { return 0 }, func() int64 { return 0 })
	require.NoError(t, err)
	scannerMetrics, err := metrics.NewScannerMetrics(meter)
	require.NoError(t, err)

	pool := workerpool.NewWorkerPool(10, inQueue, mockGateway, time.Second, 0, logger, poolMetrics)
	sc := NewScanner(30*time.Second, 60*time.Second, mockGetter, pool, inQueue, nil, logger, scannerMetrics, poolMetrics)
	trip := domain.StaleTrip{Id: uuid.New(), DriverId: uuid.New()}

	mockGetter.EXPECT().
		GetStaleTrips(gomock.Any(), 60*time.Second).
		Return([]domain.StaleTrip{trip, trip}, nil).
		Times(1)

	sc.tick(context.Background())

	assert.Equal(t, 1, pool.GetQueueSize())
}
