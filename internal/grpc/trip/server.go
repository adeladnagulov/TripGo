package trip

import (
	"context"

	"github.com/adeladnagulov/TripGo/internal/domain/trip"
	tripv1 "github.com/adeladnagulov/TripGo/internal/generated/trip/v1"
	"github.com/adeladnagulov/TripGo/internal/grpc/trip/create"
	"github.com/adeladnagulov/TripGo/internal/grpc/trip/get"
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

type GRPCServer struct {
	tripv1.UnimplementedTripServiceServer

	createTripgRPCHandler create.Handler
	getTripgRPCHandler    get.Handler
	finishTripUC          tripFinisher
	savePositionUC        positionSaver
	getPositionsUC        positionsGetter
}

func NewServer(
	createTripgRPCHandler create.Handler,
	getTripgRPCHandler get.Handler,
	finishTripUC tripFinisher,
	savePositionUC positionSaver,
	getPositionsUC positionsGetter,
) *GRPCServer {
	return &GRPCServer{
		createTripgRPCHandler: createTripgRPCHandler,
		getTripgRPCHandler:    getTripgRPCHandler,
		finishTripUC:          finishTripUC,
		savePositionUC:        savePositionUC,
		getPositionsUC:        getPositionsUC,
	}
}

func (s *GRPCServer) CreateTrip(ctx context.Context, req *tripv1.CreateTripRequest) (*tripv1.Trip, error) {
	return s.createTripgRPCHandler.CreateTrip(ctx, req)
}

func (s *GRPCServer) GetTrip(ctx context.Context, req *tripv1.GetTripRequest) (*tripv1.Trip, error) {
	return s.getTripgRPCHandler.GetTrip(ctx, req)
}
func (s *GRPCServer) FinishTrip(context.Context, *tripv1.FinishTripRequest) (*tripv1.Trip, error)
func (s *GRPCServer) AddPosition(context.Context, *tripv1.AddPositionRequest) (*tripv1.Position, error)
func (s *GRPCServer) ListPositions(context.Context, *tripv1.ListPositionsRequest) (*tripv1.ListPositionsResponse, error)
func (s *GRPCServer) mustEmbedUnimplementedTripServiceServer()
