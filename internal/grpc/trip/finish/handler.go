package finish

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	tripv1 "github.com/adeladnagulov/TripGo/internal/generated/trip/v1"
	"github.com/adeladnagulov/TripGo/internal/grpc/trip/convert"
	"github.com/adeladnagulov/TripGo/internal/grpc/trip/mapper"
)

type Handler struct {
	uc tripUseCase
}

func NewHandler(uc tripUseCase) *Handler {
	return &Handler{uc: uc}
}

func (h *Handler) FinishTrip(ctx context.Context, req *tripv1.FinishTripRequest) (*tripv1.Trip, error) {
	if req == nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"request is required",
		)
	}

	tripID, err := convert.ParseUUID(req.GetTripId(), "trip_id")
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	finishedTrip, err := h.uc.FinishTrip(ctx, tripID)
	if err != nil {
		return nil, mapper.MapError(err)
	}

	if finishedTrip == nil {
		return nil, status.Error(
			codes.Internal,
			"finish trip returned empty result",
		)
	}

	return convert.ToProtoTrip(finishedTrip), nil
}
