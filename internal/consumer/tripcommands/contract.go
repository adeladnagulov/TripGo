package tripcommands

import (
	"context"

	"github.com/adeladnagulov/TripGo/internal/domain/trip"
	"github.com/adeladnagulov/TripGo/internal/usecase/trip/create_command"
	"github.com/google/uuid"
)

//go:generate mockgen -source ${GOFILE} -destination mocks_test.go -package ${GOPACKAGE}_test

type commandExecutor interface {
	Execute(
		ctx context.Context,
		commandID uuid.UUID,
		data trip.TripData,
	) (create_command.Result, error)
}
