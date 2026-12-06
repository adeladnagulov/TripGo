package transport

import (
	"context"
	"fmt"
	"log"
	"net"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	tripv1 "github.com/adeladnagulov/TripGo/internal/generated/trip/v1"
)

type Server struct {
	grpcServer   *grpc.Server
	healthServer *health.Server
	listener     net.Listener
	addr         string
}

func New(addr string, serviceImpl tripv1.TripServiceServer, opts ...grpc.ServerOption) (*Server, error) {
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("failed to listen on %s: %w", addr, err)
	}

	grpcServer := grpc.NewServer(opts...)

	tripv1.RegisterTripServiceServer(grpcServer, serviceImpl)

	healthServer := health.NewServer()
	healthpb.RegisterHealthServer(grpcServer, healthServer)

	reflection.Register(grpcServer)

	healthServer.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	healthServer.SetServingStatus(
		"tripgo.trip.v1.TripService",
		healthpb.HealthCheckResponse_SERVING,
	)

	return &Server{
		grpcServer:   grpcServer,
		healthServer: healthServer,
		listener:     lis,
		addr:         addr,
	}, nil
}

func (s *Server) Run() error {
	log.Printf("gRPC server listening on %s", s.addr)
	return s.grpcServer.Serve(s.listener)
}

func (s *Server) Shutdown(ctx context.Context) error {
	log.Println("Shutting down gRPC server...")

	s.healthServer.SetServingStatus("", healthpb.HealthCheckResponse_NOT_SERVING)
	s.healthServer.SetServingStatus(
		"tripgo.trip.v1.TripService",
		healthpb.HealthCheckResponse_NOT_SERVING,
	)

	done := make(chan struct{})
	go func() {
		s.grpcServer.GracefulStop()
		close(done)
	}()

	select {
	case <-done:
		log.Println("gRPC server stopped gracefully")
		return nil
	case <-ctx.Done():
		s.grpcServer.Stop()
		<-done
		return ctx.Err()
	}
}

func (s *Server) GetAddr() string {
	return s.listener.Addr().String()
}

func shutdownContext(timeout time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), timeout)
}
