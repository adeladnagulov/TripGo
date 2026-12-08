package interceptors

import (
	"context"
	"log/slog"
	"time"

	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func LoggingInterceptor(logger *slog.Logger, service string) grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req any,
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (any, error) {
		start := time.Now()

		resp, err := handler(ctx, req)

		durationMs := time.Since(start).Milliseconds()
		st, _ := status.FromError(err)

		sc := trace.SpanContextFromContext(ctx)
		traceID := ""
		spanID := ""
		if sc.IsValid() {
			traceID = sc.TraceID().String()
			spanID = sc.SpanID().String()
		}

		attrs := []any{
			slog.String("service", service),
			slog.String("rpc.method", info.FullMethod),
			slog.String("rpc.grpc.status_code", st.Code().String()),
			slog.Int64("duration_ms", durationMs),
			slog.String("trace_id", traceID),
			slog.String("span_id", spanID),
		}

		switch st.Code() {
		case codes.OK, codes.Canceled, codes.InvalidArgument, codes.NotFound, codes.AlreadyExists, codes.FailedPrecondition:
			logger.Info("grpc request completed", attrs...)
		default:
			attrs = append(attrs, slog.String("error", st.Message()))
			logger.Error("grpc request failed", attrs...)
		}

		return resp, err
	}
}
