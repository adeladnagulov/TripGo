package interceptors

import (
	"context"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"google.golang.org/grpc"
	"google.golang.org/grpc/status"
)

type GRPCMetrics struct {
	duration metric.Float64Histogram
}

func NewGRPCMetrics(meter metric.Meter) (*GRPCMetrics, error) {
	duration, err := meter.Float64Histogram(
		"rpc.server.duration",
		metric.WithDescription("Duration of gRPC server requests in seconds"),
		metric.WithUnit("s"),
	)
	if err != nil {
		return nil, err
	}
	return &GRPCMetrics{duration: duration}, nil
}

func (m *GRPCMetrics) UnaryInterceptor() grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req any,
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (any, error) {
		start := time.Now()

		resp, err := handler(ctx, req)

		duration := time.Since(start).Seconds()
		st, _ := status.FromError(err)

		attrs := metric.WithAttributes(
			attribute.String("rpc.method", info.FullMethod),
			attribute.String("rpc.grpc.status_code", st.Code().String()),
		)

		m.duration.Record(ctx, duration, attrs)

		return resp, err
	}
}
