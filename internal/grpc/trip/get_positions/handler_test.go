package getpositions_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/adeladnagulov/TripGo/internal/domain/trip"
	tripv1 "github.com/adeladnagulov/TripGo/internal/generated/trip/v1"
	getpositions "github.com/adeladnagulov/TripGo/internal/grpc/trip/get_positions"
)

func requireGRPCCode(t *testing.T, err error, expectedCode codes.Code) {
	t.Helper()
	require.Error(t, err)
	st, ok := status.FromError(err)
	require.True(t, ok, "ожидалась gRPC status error, получено: %v", err)
	assert.Equal(t, expectedCode, st.Code(), "неверный gRPC код ошибки")
}

func TestHandler_ListPositions(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	testUUID := uuid.New()
	validReq := &tripv1.ListPositionsRequest{TripId: testUUID.String()}

	tests := []struct {
		name     string
		setup    func(uc *MocktripUseCase)
		req      *tripv1.ListPositionsRequest
		wantCode codes.Code
	}{
		{
			name: "success",
			setup: func(uc *MocktripUseCase) {
				uc.EXPECT().GetPositions(gomock.Any(), testUUID).Return(&trip.TripPositionsResponse{Positions: []trip.TripPosition{{Id: 1, TripId: testUUID}}}, nil)
			},
			req:      validReq,
			wantCode: codes.OK,
		},
		{
			name:     "invalid argument: bad trip_id",
			setup:    func(uc *MocktripUseCase) {},
			req:      &tripv1.ListPositionsRequest{TripId: "not-a-uuid"},
			wantCode: codes.InvalidArgument,
		},
		{
			name: "not found",
			setup: func(uc *MocktripUseCase) {
				uc.EXPECT().GetPositions(gomock.Any(), testUUID).Return(nil, trip.ErrNotFound)
			},
			req:      validReq,
			wantCode: codes.NotFound,
		},
		{
			name:  "have limitation parameters",
			setup: func(uc *MocktripUseCase) {},
			req: &tripv1.ListPositionsRequest{
				TripId: testUUID.String(),
				From:   timestamppb.New(time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)),
				To:     timestamppb.New(time.Date(2026, 12, 18, 11, 0, 0, 0, time.UTC)),
				Limit:  10,
			},
			wantCode: codes.InvalidArgument,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockUc := NewMocktripUseCase(ctrl)
			tt.setup(mockUc)
			handler := getpositions.NewHandler(mockUc)

			got, err := handler.ListPositions(context.Background(), tt.req)

			if tt.wantCode == codes.OK {
				require.NoError(t, err)
				require.NotNil(t, got)
				assert.Len(t, got.Positions, 1)
			} else {
				requireGRPCCode(t, err, tt.wantCode)
				assert.Nil(t, got)
			}
		})
	}
}
