package create

import (
	"context"

	"github.com/adeladnagulov/TripGo/internal/domain/trip"
)

type tripUseCase interface {
	CreateTrip(ctx context.Context, data trip.TripData) (*trip.Trip, error)
}
