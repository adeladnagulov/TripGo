package saveposition_test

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
	saveposition "github.com/adeladnagulov/TripGo/internal/grpc/trip/save_position"
)

func requireGRPCCode(t *testing.T, err error, expectedCode codes.Code) {
	t.Helper()
	require.Error(t, err)
	st, ok := status.FromError(err)
	require.True(t, ok, "ожидалась gRPC status error, получено: %v", err)
	assert.Equal(t, expectedCode, st.Code(), "неверный gRPC код ошибки")
}

func TestHandler_AddPosition(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	testUUID := uuid.New()
	validTime := time.Date(2023, 10, 1, 12, 0, 0, 0, time.UTC)
	validReq := &tripv1.AddPositionRequest{
		TripId:      testUUID.String(),
		Coordinates: &tripv1.Coordinates{Latitude: 55.75, Longitude: 37.61},
		RecordedAt:  timestamppb.New(validTime),
	}

	tests := []struct {
		name     string
		setup    func(uc *MocktripUseCase)
		req      *tripv1.AddPositionRequest
		wantCode codes.Code
	}{
		{
			name: "success",
			setup: func(uc *MocktripUseCase) {
				uc.EXPECT().SavePosition(gomock.Any(), testUUID, gomock.Any()).Return(&trip.TripPosition{Id: 1, TripId: testUUID}, nil)
			},
			req:      validReq,
			wantCode: codes.OK,
		},
		{
			name:     "invalid argument: bad trip_id",
			setup:    func(uc *MocktripUseCase) {},
			req:      &tripv1.AddPositionRequest{TripId: "not-a-uuid", Coordinates: validReq.Coordinates, RecordedAt: validReq.RecordedAt},
			wantCode: codes.InvalidArgument,
		},
		{
			name:     "invalid argument: bad coordinates (out of bounds)",
			setup:    func(uc *MocktripUseCase) {},
			req:      &tripv1.AddPositionRequest{TripId: testUUID.String(), Coordinates: &tripv1.Coordinates{Latitude: 999, Longitude: 999}, RecordedAt: validReq.RecordedAt},
			wantCode: codes.InvalidArgument,
		},
		{
			name:     "invalid argument: nil recorded_at",
			setup:    func(uc *MocktripUseCase) {},
			req:      &tripv1.AddPositionRequest{TripId: testUUID.String(), Coordinates: validReq.Coordinates, RecordedAt: nil},
			wantCode: codes.InvalidArgument,
		},
		{
			name: "not found",
			setup: func(uc *MocktripUseCase) {
				uc.EXPECT().SavePosition(gomock.Any(), testUUID, gomock.Any()).Return(nil, trip.ErrNotFound)
			},
			req:      validReq,
			wantCode: codes.NotFound,
		},
		{
			name: "failed precondition: trip already completed",
			setup: func(uc *MocktripUseCase) {
				uc.EXPECT().SavePosition(gomock.Any(), testUUID, gomock.Any()).Return(nil, trip.ErrTripCompleted)
			},
			req:      validReq,
			wantCode: codes.FailedPrecondition,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockUc := NewMocktripUseCase(ctrl)
			tt.setup(mockUc)
			handler := saveposition.NewHandler(mockUc)

			got, err := handler.AddPosition(context.Background(), tt.req)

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
