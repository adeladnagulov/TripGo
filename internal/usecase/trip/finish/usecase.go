package finish

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/metric"

	"github.com/adeladnagulov/TripGo/internal/domain/trip"
)

type FinishUseCase struct {
	repo           tripFinisher
	tm             txManager
	logger         *slog.Logger
	tripsComplited metric.Int64Counter
	publisher      tripEventPublisher
}

func NewFinishUseCase(repo tripFinisher, tm txManager, logger *slog.Logger, meter metric.Meter, publisher tripEventPublisher) *FinishUseCase {
	tripsСompleted, err := meter.Int64Counter(
		"tripgo.trips.completed",
		metric.WithDescription("completed trips"),
	)
	if err != nil {
		logger.Error("failed to create trips_complited metric", "error", err)
	}
	return &FinishUseCase{
		repo:           repo,
		tm:             tm,
		logger:         logger,
		tripsComplited: tripsСompleted,
		publisher:      publisher,
	}
}

func (s *FinishUseCase) FinishTrip(ctx context.Context, id uuid.UUID) (*trip.Trip, error) {
	err := s.tm.Do(ctx, func(ctx context.Context) error {
		finishTrip, err := s.repo.GetByIDForUpdate(ctx, id)
		if err != nil {
			return fmt.Errorf("get finish trip id=%v error: %w", id, err)
		}

		err = finishTrip.Finish(time.Now())
		if err != nil {
			s.logger.WarnContext(ctx, "trip already complited",
				"id", finishTrip.Id,
			)
			return err
		}

		err = s.repo.Save(ctx, finishTrip)
		if err != nil {
			return fmt.Errorf("save finish trip id=%v error: %w", id, err)
		}
		return nil
	})
	if err != nil {
		s.logger.WarnContext(ctx, "finished trip error",
			slog.String("error", err.Error()),
			"id", id,
		)
		return nil, err
	}

	finishTrip, err := s.repo.GetByID(ctx, id)
	if err != nil {
		s.logger.ErrorContext(ctx, "get finish trip error",
			slog.String("error", err.Error()),
			"id", id,
		)
		return nil, fmt.Errorf("get finish trip id=%v error: %w", id, err)
	}
	s.tripsComplited.Add(ctx, 1)
	s.logger.InfoContext(ctx, "trip finished successfully",
		"id", finishTrip.Id,
		"status", finishTrip.Status,
	)

	if err := s.publisher.PublishTripCompleted(ctx, finishTrip); err != nil {
		s.logger.ErrorContext(ctx, "failed to publish trip completed event",
			"trip_id", finishTrip.Id,
			"error", err,
		)
	}
	return finishTrip, nil
}
