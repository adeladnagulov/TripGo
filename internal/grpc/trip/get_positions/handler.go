package getpositions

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

func (h *Handler) ListPositions(ctx context.Context, req *tripv1.ListPositionsRequest) (*tripv1.ListPositionsResponse, error) {
	if req == nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"request is required",
		)
	}

	if req.GetFrom() != nil ||
		req.GetTo() != nil ||
		req.GetLimit() != 0 {
		return nil, status.Error(
			codes.InvalidArgument,
			"position filters (from, to, limit) are not supported yet",
		)
	}

	tripID, err := convert.ParseUUID(req.GetTripId(), "trip_id")
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	// from, err := convert.TimeFromProto(req.GetFrom())
	// if err != nil {
	// 	return nil, status.Error(codes.InvalidArgument, err.Error())
	// }
	// to, err := convert.TimeFromProto(req.GetTo())
	// if err != nil {
	// 	return nil, status.Error(codes.InvalidArgument, err.Error())
	// }
	// limit := req.GetLimit()
	positions, err := h.uc.GetPositions(ctx, tripID)
	if err != nil {
		return nil, mapper.MapError(err)
	}

	if positions == nil {
		return nil, status.Error(
			codes.Internal,
			"get positions returned empty result",
		)
	}

	return convert.ToProtoPositions(positions), err
}
