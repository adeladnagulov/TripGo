package trip

import (
	"context"

	"github.com/adeladnagulov/TripGo/internal/domain/trip"
	tripv1 "github.com/adeladnagulov/TripGo/internal/generated/trip/v1"
	"github.com/adeladnagulov/TripGo/internal/grpc/trip/create"
	"github.com/google/uuid"
)

type tripGetter interface {
	GetTrip(ctx context.Context, id uuid.UUID) (*trip.Trip, error)
}

type tripFinisher interface {
	FinishTrip(ctx context.Context, id uuid.UUID) (*trip.Trip, error)
}

type positionSaver interface {
	SavePosition(ctx context.Context, tripID uuid.UUID, data trip.PositionData) (*trip.TripPosition, error)
}

type positionsGetter interface {
	GetPositions(ctx context.Context, tripID uuid.UUID) (*trip.TripPositionsResponse, error)
}

type gRPCServer struct {
	tripv1.UnimplementedTripServiceServer

	creategRPCHandler create.Handler
	getTripUC         tripGetter
	finishTripUC      tripFinisher
	savePositionUC    positionSaver
	getPositionsUC    positionsGetter
}

func NewServer(
	creategRPCHandler create.Handler,
	getTripUC tripGetter,
	finishTripUC tripFinisher,
	savePositionUC positionSaver,
	getPositionsUC positionsGetter,
) *gRPCServer {
	return &gRPCServer{
		creategRPCHandler: creategRPCHandler,
		getTripUC:         getTripUC,
		finishTripUC:      finishTripUC,
		savePositionUC:    savePositionUC,
		getPositionsUC:    getPositionsUC,
	}
}
