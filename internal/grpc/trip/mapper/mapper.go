package mapper

import (
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/adeladnagulov/TripGo/internal/domain/trip"
	"github.com/adeladnagulov/TripGo/internal/http/domainerror"
)

func MapError(err error) error {
	if err == nil {
		return nil
	}

	switch {
	case domainerror.IsValidationError(err):
		return status.Error(codes.InvalidArgument, "invalid request")
	case errors.Is(err, trip.ErrNotFound):
		return status.Error(codes.NotFound, "trip not found")
	case errors.Is(err, trip.ErrTripCompleted):
		return status.Error(codes.FailedPrecondition, "trip completed")
	case errors.Is(err, trip.ErrDriverBusy):
		return status.Error(codes.AlreadyExists, "driver busy")
	default:
		return status.Error(codes.Internal, "internal server error")
	}
}
