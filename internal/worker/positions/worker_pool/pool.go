package workerpool

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/adeladnagulov/TripGo/internal/domain/trip"
	currentlyinqueue "github.com/adeladnagulov/TripGo/internal/worker/positions/currently_in_queue"
	"github.com/adeladnagulov/TripGo/internal/worker/positions/metrics"
	"github.com/google/uuid"
)

var workerTracer = otel.Tracer("worker_pool")

type WorkerPool struct {
	queue       chan Task
	inQueue     *currentlyinqueue.InQueue
	pushGateway Gateway
	pushTimeout time.Duration
	workers     int
	logger      *slog.Logger

	metrics       *metrics.PoolMetrics
	activeWorkers atomic.Int64
	wg            sync.WaitGroup

	stopMu sync.Mutex
	closed bool
	done   chan struct{}
}

type Task struct {
	Id          uuid.UUID
	Trip        trip.StaleTrip
	ScannerSpan trace.SpanContext
}

func NewWorkerPool(
	queueSize int,
	inQueue *currentlyinqueue.InQueue,
	pushGateway Gateway,
	pushTimeout time.Duration,
	workers int,
	logger *slog.Logger,
	poolMetrics *metrics.PoolMetrics,
) *WorkerPool {
	return &WorkerPool{
		queue:       make(chan Task, queueSize),
		inQueue:     inQueue,
		pushGateway: pushGateway,
		pushTimeout: pushTimeout,
		workers:     workers,
		logger:      logger,
		metrics:     poolMetrics,
		done:        make(chan struct{}),
	}
}

func (wp *WorkerPool) Submit(task Task) bool {
	wp.stopMu.Lock()
	defer wp.stopMu.Unlock()

	if wp.closed {
		return false
	}

	select {
	case wp.queue <- task:
		return true
	default:
		return false
	}
}

func (wp *WorkerPool) Start(ctx context.Context) {
	for i := 0; i < wp.workers; i++ {
		wp.wg.Add(1)
		go wp.worker(ctx, i)
	}

	go func() {
		wp.wg.Wait()
		close(wp.done)
	}()
}

func (wp *WorkerPool) Stop(ctx context.Context) error {
	wp.stopMu.Lock()

	if !wp.closed {
		wp.closed = true
		close(wp.queue)
	}
	wp.stopMu.Unlock()

	select {
	case <-wp.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (wp *WorkerPool) worker(ctx context.Context, id int) {
	defer wp.wg.Done()
	wp.logger.DebugContext(ctx, "worker started", slog.Int("worker_id", id))
	defer wp.logger.DebugContext(ctx, "worker stopped", slog.Int("worker_id", id))

	for {
		select {
		case <-ctx.Done():
			return
		case task, ok := <-wp.queue:
			if !ok {
				return
			}
			if ctx.Err() != nil {
				return
			}
			wp.processTrip(ctx, task, id)
		}
	}
}

func (wp *WorkerPool) processTrip(ctx context.Context, task Task, workerId int) {
	if !wp.inQueue.IsCurrent(task.Trip.Id, task.Id) {
		wp.metrics.RecordRequest(ctx, "cancelled")
		wp.logger.DebugContext(ctx, "task cancelled, skipping",
			slog.String("id", task.Trip.Id.String()),
			slog.Int("worker_id", workerId),
		)
		return
	}

	wp.activeWorkers.Add(1)
	defer wp.activeWorkers.Add(-1)

	spanCtx, span := workerTracer.Start(ctx, "worker.process_trip",
		trace.WithLinks(trace.Link{
			SpanContext: task.ScannerSpan,
		}),
	)
	span.SetAttributes(attribute.String("trip.id", task.Trip.Id.String()))
	defer span.End()

	pushCtx, cancel := context.WithTimeout(spanCtx, wp.pushTimeout)
	defer cancel()

	start := time.Now()
	err := wp.pushGateway.ReuestPosition(pushCtx, task.Trip.Id, task.Trip.DriverId)
	duration := time.Since(start)

	wp.inQueue.Remove(task.Trip.Id, task.Id)

	result := "success"
	if err != nil {
		result = "error"
		wp.logger.WarnContext(ctx, "push request failed",
			slog.String("error", err.Error()),
			slog.String("id", task.Trip.Id.String()),
			slog.Int("worker_id", workerId),
		)
	} else {
		wp.logger.InfoContext(ctx, "push request sent",
			slog.String("id", task.Trip.Id.String()),
			slog.Int("worker_id", workerId),
		)
	}

	wp.metrics.RecordRequest(ctx, result)
	wp.metrics.RecordDuration(ctx, duration, result)
}

func (wp *WorkerPool) GetActiveWorkers() int64 {
	return wp.activeWorkers.Load()
}

func (wp *WorkerPool) GetQueueSize() int {
	return len(wp.queue)
}
