package finish

import (
	"context"

	"github.com/adeladnagulov/TripGo/internal/domain/trip"
	"github.com/google/uuid"
)

type tripUseCase interface {
	FinishTrip(ctx context.Context, id uuid.UUID) (*trip.Trip, error)
}
