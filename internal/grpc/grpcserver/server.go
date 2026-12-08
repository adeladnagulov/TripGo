package grpcserver

import (
	"context"

	tripv1 "github.com/adeladnagulov/TripGo/internal/generated/trip/v1"
	"github.com/adeladnagulov/TripGo/internal/grpc/trip/create"
	"github.com/adeladnagulov/TripGo/internal/grpc/trip/finish"
	"github.com/adeladnagulov/TripGo/internal/grpc/trip/get"
	getpositions "github.com/adeladnagulov/TripGo/internal/grpc/trip/get_positions"
	saveposition "github.com/adeladnagulov/TripGo/internal/grpc/trip/save_position"
)

type GRPCServer struct {
	tripv1.UnimplementedTripServiceServer

	createGRPCHandler       *create.Handler
	getGRPCHandler          *get.Handler
	finishGRPCHandler       *finish.Handler
	savePositionGRPCHandler *saveposition.Handler
	getPositionsGRPCHandler *getpositions.Handler
}

var _ tripv1.TripServiceServer = (*GRPCServer)(nil)

func NewServer(
	createGRPCHandler *create.Handler,
	getGRPCHandler *get.Handler,
	finishGRPCHandler *finish.Handler,
	savePositionGRPCHandler *saveposition.Handler,
	getPositionsGRPCHandler *getpositions.Handler,
) *GRPCServer {
	return &GRPCServer{
		createGRPCHandler:       createGRPCHandler,
		getGRPCHandler:          getGRPCHandler,
		finishGRPCHandler:       finishGRPCHandler,
		savePositionGRPCHandler: savePositionGRPCHandler,
		getPositionsGRPCHandler: getPositionsGRPCHandler,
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
	return s.savePositionGRPCHandler.AddPosition(ctx, req)
}

func (s *GRPCServer) ListPositions(ctx context.Context, req *tripv1.ListPositionsRequest) (*tripv1.ListPositionsResponse, error) {
	return s.getPositionsGRPCHandler.ListPositions(ctx, req)
}
