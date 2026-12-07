package transport

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"net"
	"time"

	"go.opentelemetry.io/otel/metric"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	tripv1 "github.com/adeladnagulov/TripGo/internal/generated/trip/v1"
	"github.com/adeladnagulov/TripGo/internal/grpc/interceptors"
)

type Server struct {
	grpcServer   *grpc.Server
	healthServer *health.Server
	listener     net.Listener
	addr         string
	logger       *slog.Logger
}

func New(
	addr string,
	serviceImpl tripv1.TripServiceServer,
	logger *slog.Logger,
	meter metric.Meter,
	opts ...grpc.ServerOption,
) (*Server, error) {
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("failed to listen on %s: %w", addr, err)
	}

	grpcMetrics, err := interceptors.NewGRPCMetrics(meter)
	if err != nil {
		lis.Close()
		return nil, fmt.Errorf("failed to create grpc metrics: %w", err)
	}

	unaryChain := grpc.ChainUnaryInterceptor(
		interceptors.TracingInterceptor("trip-service"),
		interceptors.LoggingInterceptor(logger, "trip-service"),
		grpcMetrics.UnaryInterceptor(),
		interceptors.RecoveryInterceptor(),
	)
	allOpts := append([]grpc.ServerOption{unaryChain}, opts...)

	grpcServer := grpc.NewServer(allOpts...)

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
		logger:       logger,
	}, nil
}

func (s *Server) Run() error {
	s.logger.Info("gRPC server listening", "addr", s.addr)
	return s.grpcServer.Serve(s.listener)
}

func (s *Server) Shutdown(ctx context.Context) error {
	s.logger.Info("shutting down gRPC server")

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
