package push

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	"github.com/adeladnagulov/TripGo/internal/config"
	pushv1 "github.com/adeladnagulov/TripGo/internal/generated/push/v1"
)

var gatewayTracer = otel.Tracer("push_gateway")

type Gateway struct {
	conn     *grpc.ClientConn
	client   pushv1.PushServiceClient
	timeout  time.Duration
	logger   *slog.Logger
	duration metric.Float64Histogram
}

func NewGateway(cfg *config.Config, logger *slog.Logger, meter metric.Meter) (*Gateway, error) {
	conn, err := grpc.NewClient(
		cfg.PushGRPCAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
	)
	if err != nil {
		return nil, err
	}

	duration, err := meter.Float64Histogram(
		"rpc.client.duration",
		metric.WithDescription("Duration of gRPC client requests in seconds"),
		metric.WithUnit("s"),
	)
	if err != nil {
		conn.Close()
		return nil, err
	}

	return &Gateway{
		conn:     conn,
		client:   pushv1.NewPushServiceClient(conn),
		timeout:  cfg.PushRequestTimeout,
		logger:   logger,
		duration: duration,
	}, nil
}

func (g *Gateway) Close() error {
	return g.conn.Close()
}

func (g *Gateway) ReuestPosition(ctx context.Context, tripId, driverId uuid.UUID) error {
	ctx, span := gatewayTracer.Start(ctx, "push_gateway.request_position",
		trace.WithAttributes(
			attribute.String("trip.id", tripId.String()),
			attribute.String("driver.id", driverId.String()),
		),
	)
	defer span.End()

	ctx, cancel := context.WithTimeout(ctx, g.timeout)
	defer cancel()

	req := &pushv1.SendPushRequest{
		RequestId:   uuid.New().String(),
		RecipientId: driverId.String(),
		Kind:        pushv1.PushKind_PUSH_KIND_REQUEST_POSITION,
		Data: map[string]string{
			"trip_id": tripId.String(),
		},
	}

	start := time.Now()
	_, err := g.client.SendPush(ctx, req)
	durationSec := time.Since(start).Seconds()

	code := status.Code(err)

	g.duration.Record(ctx, durationSec,
		metric.WithAttributes(
			attribute.String("rpc.method", "/tripgo.push.v1.PushService/SendPush"),
			attribute.String("rpc.grpc.status_code", code.String()),
		),
	)

	if err != nil {
		switch code {
		case codes.Unavailable:
			g.logger.WarnContext(ctx, "push service unavailable",
				"trip_id", tripId.String(),
				"driver_id", driverId.String(),
			)
		case codes.DeadlineExceeded:
			g.logger.WarnContext(ctx, "push service deadline exceeded",
				"trip_id", tripId.String(),
				"driver_id", driverId.String(),
				"timeout", g.timeout.String(),
			)
		case codes.ResourceExhausted:
			g.logger.WarnContext(ctx, "push service resource exhausted",
				"trip_id", tripId.String(),
				"driver_id", driverId.String(),
			)
		default:
			g.logger.ErrorContext(ctx, "push service request failed",
				"trip_id", tripId.String(),
				"driver_id", driverId.String(),
				"grpc_code", code.String(),
				"error", err,
			)
			span.RecordError(err)
		}
		return err
	}

	return nil
}
