package tripcommands

import (
	"context"

	"github.com/google/uuid"

	"github.com/adeladnagulov/TripGo/internal/domain/trip"
	"github.com/adeladnagulov/TripGo/internal/usecase/trip/createcommand"
)

//go:generate mockgen -source ${GOFILE} -destination mocks_test.go -package ${GOPACKAGE}_test

type commandExecutor interface {
	Execute(
		ctx context.Context,
		commandID uuid.UUID,
		data trip.TripData,
	) (createcommand.Result, error)
}
