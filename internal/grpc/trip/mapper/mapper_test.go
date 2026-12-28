package mapper

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/adeladnagulov/TripGo/internal/domain/trip"
	"github.com/adeladnagulov/TripGo/internal/http/helper/decode"
)

func TestMapError(t *testing.T) {
	var validateErr *decode.ValidationErr
	tests := []struct {
		name    string
		err     error
		wantErr error
	}{
		{
			name:    "nil error",
			err:     nil,
			wantErr: nil,
		},
		{
			name:    "invalid request",
			err:     validateErr,
			wantErr: status.Error(codes.InvalidArgument, "invalid request"),
		},
		{
			name:    "trip not found",
			err:     trip.ErrNotFound,
			wantErr: status.Error(codes.NotFound, "trip not found"),
		},
		{
			name:    "trip completed",
			err:     trip.ErrTripCompleted,
			wantErr: status.Error(codes.FailedPrecondition, "trip completed"),
		},
		{
			name:    "driver busy",
			err:     trip.ErrDriverBusy,
			wantErr: status.Error(codes.AlreadyExists, "driver busy"),
		},
		{
			name:    "internal server error",
			err:     errors.New("test error"),
			wantErr: status.Error(codes.Internal, "internal server error"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotErr := MapError(tt.err)
			assert.ErrorIs(t, gotErr, tt.wantErr)
		})
	}
}
