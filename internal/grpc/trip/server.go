package trip

import (
	"context"

	"github.com/adeladnagulov/TripGo/internal/domain/trip"
	tripv1 "github.com/adeladnagulov/TripGo/internal/generated/trip/v1"
	"github.com/adeladnagulov/TripGo/internal/grpc/trip/create"
	"github.com/adeladnagulov/TripGo/internal/grpc/trip/finish"
	"github.com/adeladnagulov/TripGo/internal/grpc/trip/get"
	saveposition "github.com/adeladnagulov/TripGo/internal/grpc/trip/save_position"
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

	createGRPCHandler   create.Handler
	getGRPCHandler      get.Handler
	finishGRPCHandler   finish.Handler
	savePositionHandler saveposition.Handler
	getPositionsUC      positionsGetter
}

func NewServer(
	createGRPCHandler create.Handler,
	getGRPCHandler get.Handler,
	finishGRPCHandler finish.Handler,
	savePositionHandler saveposition.Handler,
	getPositionsUC positionsGetter,
) *GRPCServer {
	return &GRPCServer{
		createGRPCHandler:   createGRPCHandler,
		getGRPCHandler:      getGRPCHandler,
		finishGRPCHandler:   finishGRPCHandler,
		savePositionHandler: savePositionHandler,
		getPositionsUC:      getPositionsUC,
	}
}

func (s *GRPCServer) CreateTrip(ctx context.Context, req *tripv1.CreateTripRequest) (*tripv1.Trip, error) {
	return s.createGRPCHandler.CreateTrip(ctx, req)
}

func (s *GRPCServer) GetTrip(ctx context.Context, req *tripv1.GetTripRequest) (*tripv1.Trip, error) {
	return s.getGRPCHandler.GetTrip(ctx, req)
}

func (s *GRPCServer) FinishTrip(ctx context.Context, req *tripv1.FinishTripRequest) (*tripv1.Trip, error) {
	return s.finishGRPCHandler.FinishTrip(ctx, req)
}

func (s *GRPCServer) AddPosition(ctx context.Context, req *tripv1.AddPositionRequest) (*tripv1.Position, error) {
	return s.savePositionHandler.AddPosition(ctx, req)
}

func (s *GRPCServer) ListPositions(context.Context, *tripv1.ListPositionsRequest) (*tripv1.ListPositionsResponse, error)
func (s *GRPCServer) mustEmbedUnimplementedTripServiceServer()
