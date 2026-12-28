package finish_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/adeladnagulov/TripGo/internal/domain/trip"
	tripv1 "github.com/adeladnagulov/TripGo/internal/generated/trip/v1"
	"github.com/adeladnagulov/TripGo/internal/grpc/trip/finish"
)

func requireGRPCCode(t *testing.T, err error, expectedCode codes.Code) {
	t.Helper()
	require.Error(t, err)
	st, ok := status.FromError(err)
	require.True(t, ok, "ожидалась gRPC status error, получено: %v", err)
	assert.Equal(t, expectedCode, st.Code(), "неверный gRPC код ошибки")
}

func TestHandler_FinishTrip(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	testUUID := uuid.New()
	validReq := &tripv1.FinishTripRequest{TripId: testUUID.String()}

	tests := []struct {
		name     string
		setup    func(uc *MocktripUseCase)
		req      *tripv1.FinishTripRequest
		wantCode codes.Code
	}{
		{
			name: "success",
			setup: func(uc *MocktripUseCase) {
				uc.EXPECT().FinishTrip(gomock.Any(), testUUID).Return(&trip.Trip{Id: testUUID, Status: trip.Completed}, nil)
			},
			req:      validReq,
			wantCode: codes.OK,
		},
		{
			name:     "invalid argument: bad trip_id",
			setup:    func(uc *MocktripUseCase) {},
			req:      &tripv1.FinishTripRequest{TripId: "not-a-uuid"},
			wantCode: codes.InvalidArgument,
		},
		{
			name: "not found",
			setup: func(uc *MocktripUseCase) {
				uc.EXPECT().FinishTrip(gomock.Any(), testUUID).Return(nil, trip.ErrNotFound)
			},
			req:      validReq,
			wantCode: codes.NotFound,
		},
		{
			name: "failed precondition: already completed",
			setup: func(uc *MocktripUseCase) {
				uc.EXPECT().FinishTrip(gomock.Any(), testUUID).Return(nil, trip.ErrTripCompleted)
			},
			req:      validReq,
			wantCode: codes.FailedPrecondition,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockUc := NewMocktripUseCase(ctrl)
			tt.setup(mockUc)
			handler := finish.NewHandler(mockUc)

			got, err := handler.FinishTrip(context.Background(), tt.req)

			if tt.wantCode == codes.OK {
				require.NoError(t, err)
				require.NotNil(t, got)
			} else {
				requireGRPCCode(t, err, tt.wantCode)
				assert.Nil(t, got)
			}
		})
	}
}
