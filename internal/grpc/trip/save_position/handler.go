package saveposition

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/adeladnagulov/TripGo/internal/domain/trip"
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

func (h *Handler) AddPosition(ctx context.Context, req *tripv1.AddPositionRequest) (*tripv1.Position, error) {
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
	coordinates, err := convert.FromProtoCoordinates(req.GetCoordinates(), "coordinates")
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	recordedAt, err := convert.TimeFromProto(req.GetRecordedAt())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	posData := trip.PositionData{
		Coordinates: coordinates,
		RecordedAt:  recordedAt,
	}
	tripPosition, err := h.uc.SavePosition(ctx, tripID, posData)
	if err != nil {
		return nil, mapper.MapError(err)
	}

	if tripPosition == nil {
		return nil, status.Error(
			codes.Internal,
			"save positions returned empty result",
		)
	}

	return convert.ToProtoPosition(*tripPosition), nil
}
