package getpositions

import (
	"context"

	"github.com/google/uuid"

	"github.com/adeladnagulov/TripGo/internal/domain/trip"
)

//go:generate mockgen -source ${GOFILE} -destination mocks_test.go -package ${GOPACKAGE}_test

type tripUseCase interface {
	GetPositions(ctx context.Context, tripId uuid.UUID) (*trip.TripPositionsResponse, error)
}
