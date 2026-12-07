package create_command

import (
	"context"

	"github.com/google/uuid"

	"github.com/adeladnagulov/TripGo/internal/domain/trip"
)

//go:generate mockgen -source ${GOFILE} -destination mocks_test.go -package ${GOPACKAGE}_test

type processedCommandsRepository interface {
	Exists(ctx context.Context, commandID uuid.UUID) (bool, error)
	Insert(ctx context.Context, commandID uuid.UUID, tripID uuid.UUID) (bool, error)
}

type tripCreator interface {
	CreateTrip(ctx context.Context, data trip.TripData) (*trip.Trip, error)
}

type txManager interface {
	Do(ctx context.Context, fn func(ctx context.Context) error) error
}
