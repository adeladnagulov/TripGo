package create_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gomock "go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/adeladnagulov/TripGo/internal/domain/trip"
	tripv1 "github.com/adeladnagulov/TripGo/internal/generated/trip/v1"
	"github.com/adeladnagulov/TripGo/internal/grpc/trip/create"
)

func requireGRPCCode(t *testing.T, err error, expectedCode codes.Code) {
	t.Helper()
	require.Error(t, err)
	st, ok := status.FromError(err)
	require.True(t, ok, "ожидалась gRPC status error, получено: %v", err)
	assert.Equal(t, expectedCode, st.Code(), "неверный gRPC код ошибки")
}

func TestHandler_CreateTrip(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	testUUID := uuid.New()
	validReq := &tripv1.CreateTripRequest{
		UserId:     testUUID.String(),
		DriverId:   testUUID.String(),
		StartPoint: &tripv1.Coordinates{Latitude: 55.75, Longitude: 37.61},
		EndPoint:   &tripv1.Coordinates{Latitude: 59.93, Longitude: 30.33},
		Price:      1500,
	}

	tests := []struct {
		name     string
		setup    func(uc *MocktripUseCase)
		req      *tripv1.CreateTripRequest
		wantCode codes.Code
	}{
		{
			name: "success",
			setup: func(uc *MocktripUseCase) {
				uc.EXPECT().CreateTrip(gomock.Any(), gomock.Any()).Return(&trip.Trip{Id: testUUID}, nil)
			},
			req:      validReq,
			wantCode: codes.OK,
		},
		{
			name:     "invalid argument: bad user_id",
			setup:    func(uc *MocktripUseCase) {},
			req:      &tripv1.CreateTripRequest{UserId: "not-a-uuid", Price: 100},
			wantCode: codes.InvalidArgument,
		},
		{
			name:     "invalid argument: negative price",
			setup:    func(uc *MocktripUseCase) {},
			req:      &tripv1.CreateTripRequest{UserId: testUUID.String(), DriverId: testUUID.String(), Price: -10},
			wantCode: codes.InvalidArgument,
		},
		{
			name: "already exists: driver busy",
			setup: func(uc *MocktripUseCase) {
				uc.EXPECT().CreateTrip(gomock.Any(), gomock.Any()).Return(nil, trip.ErrDriverBusy)
			},
			req:      validReq,
			wantCode: codes.AlreadyExists,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockUc := NewMocktripUseCase(ctrl)
			tt.setup(mockUc)

			handler := create.NewHandler(mockUc)
			got, err := handler.CreateTrip(context.Background(), tt.req)

			if tt.wantCode == codes.OK {
				require.NoError(t, err)
				require.NotNil(t, got)
				assert.Equal(t, testUUID.String(), got.Id)
			} else {
				requireGRPCCode(t, err, tt.wantCode)
				assert.Nil(t, got)
			}
		})
	}
}
