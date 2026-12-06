package create

import (
	"context"

	domaintrip "github.com/adeladnagulov/TripGo/internal/domain/trip"
	tripv1 "github.com/adeladnagulov/TripGo/internal/generated/trip/v1"
	"github.com/adeladnagulov/TripGo/internal/grpc/trip/convert"
	"github.com/adeladnagulov/TripGo/internal/grpc/trip/mapper"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Handler struct {
	uc tripUseCase
}

func NewHandler(uc tripUseCase) *Handler {
	return &Handler{uc: uc}
}

func (h *Handler) CreateTrip(
	ctx context.Context,
	req *tripv1.CreateTripRequest,
) (*tripv1.Trip, error) {
	if req == nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"request is required",
		)
	}

	userID, err := convert.ParseUUID(req.GetUserId(), "user_id")
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	driverID, err := convert.ParseUUID(req.GetDriverId(), "driver_id")
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	startPoint, err := convert.FromProtoCoordinates(
		req.GetStartPoint(),
		"start_point",
	)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	endPoint, err := convert.FromProtoCoordinates(
		req.GetEndPoint(),
		"end_point",
	)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	if req.GetPrice() < 0 {
		return nil, status.Error(
			codes.InvalidArgument,
			"price must be non-negative",
		)
	}

	data := domaintrip.TripData{
		UserId:     userID,
		DriverId:   driverID,
		StartPoint: startPoint,
		EndPoint:   endPoint,
		Price:      req.GetPrice(),
	}

	createdTrip, err := h.uc.CreateTrip(ctx, data)
	if err != nil {
		return nil, mapper.MapError(err)
	}

	if createdTrip == nil {
		return nil, status.Error(
			codes.Internal,
			"create trip returned empty result",
		)
	}

	return convert.ToProtoTrip(createdTrip), nil
}
