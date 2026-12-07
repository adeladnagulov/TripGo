package tripcommands

import (
	"context"
	"fmt"

	"github.com/adeladnagulov/TripGo/internal/usecase/trip/create_command"
)

type Handler struct {
	uc commandExecutor
}

func NewHandler(uc commandExecutor) *Handler {
	return &Handler{
		uc: uc,
	}
}

func (h *Handler) Handle(
	ctx context.Context,
	payload []byte,
) (create_command.Result, error) {
	command, err := decodeCommand(payload)
	if err != nil {
		return "", &ProcessingError{
			Reason: ReasonDecode,
			Err:    err,
		}
	}

	commandID, data, err := command.ToDomain()
	if err != nil {
		return "", &ProcessingError{
			Reason: ReasonValidation,
			Err:    err,
		}
	}

	result, err := h.uc.Execute(ctx, commandID, data)
	if err != nil {
		return "", &ProcessingError{
			Reason: ReasonProcessing,
			Err:    fmt.Errorf("execute create command: %w", err),
		}
	}

	return result, nil
}
