package create_command

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/metric"

	"github.com/adeladnagulov/TripGo/internal/domain/trip"
)

var ErrDuplicateCommand = errors.New("duplicate command")

type Result string

const (
	ResultCreated   Result = "created"
	ResultDuplicate Result = "duplicate"
)

type CreateCommandUseCase struct {
	commands          processedCommandsRepository
	creator           tripCreator
	tm                txManager
	logger            *slog.Logger
	commandsProcessed metric.Int64Counter
}

func NewCreateCommandUseCase(
	commands processedCommandsRepository,
	creator tripCreator,
	tm txManager,
	logger *slog.Logger,
	meter metric.Meter,
) *CreateCommandUseCase {
	commandsProcessed, err := meter.Int64Counter(
		"tripgo.commands.processed",
		metric.WithDescription("successfully processed create trip commands"),
	)
	if err != nil {
		logger.Error("failed to create commands_processed metric", "error", err)
	}

	return &CreateCommandUseCase{
		commands:          commands,
		creator:           creator,
		tm:                tm,
		logger:            logger,
		commandsProcessed: commandsProcessed,
	}
}

func (uc *CreateCommandUseCase) Execute(
	ctx context.Context,
	commandID uuid.UUID,
	data trip.TripData,
) (Result, error) {
	var result Result

	err := uc.tm.Do(ctx, func(ctx context.Context) error {
		exists, err := uc.commands.Exists(ctx, commandID)
		if err != nil {
			return fmt.Errorf("check processed command: %w", err)
		}

		if exists {
			result = ResultDuplicate
			return nil
		}

		createdTrip, err := uc.creator.CreateTrip(ctx, data)
		if err != nil {
			return fmt.Errorf("create trip from command: %w", err)
		}

		if createdTrip == nil {
			return errors.New("create trip returned nil")
		}

		inserted, err := uc.commands.Insert(ctx, commandID, createdTrip.Id)
		if err != nil {
			return fmt.Errorf("save processed command: %w", err)
		}

		if !inserted {
			result = ResultDuplicate
			return ErrDuplicateCommand
		}

		result = ResultCreated
		return nil
	})

	if errors.Is(err, ErrDuplicateCommand) {
		uc.logger.InfoContext(ctx, "command processed as duplicate",
			slog.String("command_id", commandID.String()),
			slog.String("driver_id", data.DriverId.String()),
		)
		return ResultDuplicate, nil
	}

	if err != nil {
		uc.logger.WarnContext(ctx, "create command processing error",
			slog.String("command_id", commandID.String()),
			slog.String("driver_id", data.DriverId.String()),
			slog.String("error", err.Error()),
		)
		return "", err
	}

	if result == ResultCreated {
		uc.commandsProcessed.Add(ctx, 1)
		uc.logger.InfoContext(ctx, "command processed successfully, trip created",
			slog.String("command_id", commandID.String()),
			slog.String("driver_id", data.DriverId.String()),
		)
	}

	return result, nil
}
