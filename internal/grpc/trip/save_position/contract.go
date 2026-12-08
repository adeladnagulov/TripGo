package saveposition

import (
	"context"

	"github.com/google/uuid"

	"github.com/adeladnagulov/TripGo/internal/domain/trip"
)

//go:generate mockgen -source ${GOFILE} -destination mocks_test.go -package ${GOPACKAGE}_test

type tripUseCase interface {
	SavePosition(ctx context.Context, tripId uuid.UUID, posData trip.PositionData) (*trip.TripPosition, error)
}
