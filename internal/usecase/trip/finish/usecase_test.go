package finish_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/metric/noop"
	"go.uber.org/mock/gomock"

	"github.com/adeladnagulov/TripGo/internal/domain/trip"
	"github.com/adeladnagulov/TripGo/internal/usecase/trip/finish"
)

func TestFinishTrip(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	ctx := context.Background()
	testUUID := uuid.New()

	saveErr := errors.New("db constraint error")
	getErr := errors.New("db connection lost")

	tests := []struct {
		name       string
		setup      func(repo *MocktripFinisher, tm *MocktxManager, pub *MocktripEventPublisher)
		wantStatus trip.Status
		wantErr    error
	}{
		{
			name: "success",
			setup: func(repo *MocktripFinisher, tx *MocktxManager, pub *MocktripEventPublisher) {
				activeTrip := &trip.Trip{
					Id:         testUUID,
					DriverId:   testUUID,
					UserId:     testUUID,
					StartPoint: trip.Coordinates{Lat: 12.12, Lon: 12.12},
					EndPoint:   trip.Coordinates{Lat: 13.13, Lon: 13.13},
					Price:      67,
					Status:     trip.Active,
					StartedAt:  time.Now(),
				}
				completedTrip := &trip.Trip{
					Id:         testUUID,
					DriverId:   testUUID,
					UserId:     testUUID,
					StartPoint: trip.Coordinates{Lat: 12.12, Lon: 12.12},
					EndPoint:   trip.Coordinates{Lat: 13.13, Lon: 13.13},
					Price:      67,
					Status:     trip.Completed,
					StartedAt:  time.Now(),
				}

				tx.EXPECT().Do(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(ctx context.Context) error) error {
					return fn(ctx)
				})
				repo.EXPECT().GetByIDForUpdate(gomock.Any(), testUUID).Return(activeTrip, nil)
				repo.EXPECT().Save(gomock.Any(), activeTrip).Return(nil)
				repo.EXPECT().GetByID(gomock.Any(), testUUID).Return(completedTrip, nil)

				pub.EXPECT().PublishTripCompleted(gomock.Any(), completedTrip).Return(nil)
			},
			wantStatus: trip.Completed,
			wantErr:    nil,
		},
		{
			name: "publish fails but trip finishes successfully",
			setup: func(repo *MocktripFinisher, tx *MocktxManager, pub *MocktripEventPublisher) {
				activeTrip := &trip.Trip{Id: testUUID, Status: trip.Active, StartedAt: time.Now()}
				completedTrip := &trip.Trip{Id: testUUID, Status: trip.Completed, StartedAt: time.Now()}

				tx.EXPECT().Do(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(ctx context.Context) error) error {
					return fn(ctx)
				})
				repo.EXPECT().GetByIDForUpdate(gomock.Any(), testUUID).Return(activeTrip, nil)
				repo.EXPECT().Save(gomock.Any(), activeTrip).Return(nil)
				repo.EXPECT().GetByID(gomock.Any(), testUUID).Return(completedTrip, nil)

				pub.EXPECT().PublishTripCompleted(gomock.Any(), completedTrip).Return(errors.New("kafka is down"))
			},
			wantStatus: trip.Completed,
			wantErr:    nil,
		},
		{
			name: "trip not found",
			setup: func(repo *MocktripFinisher, tx *MocktxManager, pub *MocktripEventPublisher) {
				tx.EXPECT().Do(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(ctx context.Context) error) error {
					return fn(ctx)
				})
				repo.EXPECT().GetByIDForUpdate(gomock.Any(), testUUID).Return(nil, trip.ErrNotFound)
			},
			wantErr: trip.ErrNotFound,
		},
		{
			name: "trip has already been completed",
			setup: func(repo *MocktripFinisher, tx *MocktxManager, pub *MocktripEventPublisher) {
				tx.EXPECT().Do(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(ctx context.Context) error) error {
					return fn(ctx)
				})
				repo.EXPECT().GetByIDForUpdate(gomock.Any(), testUUID).Return(&trip.Trip{
					Id:         testUUID,
					DriverId:   testUUID,
					UserId:     testUUID,
					StartPoint: trip.Coordinates{Lat: 12.12, Lon: 12.12},
					EndPoint:   trip.Coordinates{Lat: 13.13, Lon: 13.13},
					Price:      67,
					Status:     trip.Completed,
					StartedAt:  time.Now(),
				}, nil)
			},
			wantStatus: trip.Completed,
			wantErr:    trip.ErrTripCompleted,
		},
		{
			name: "failed save trip",
			setup: func(repo *MocktripFinisher, tx *MocktxManager, pub *MocktripEventPublisher) {
				activeTrip := &trip.Trip{
					Id:         testUUID,
					DriverId:   testUUID,
					UserId:     testUUID,
					StartPoint: trip.Coordinates{Lat: 12.12, Lon: 12.12},
					EndPoint:   trip.Coordinates{Lat: 13.13, Lon: 13.13},
					Price:      67,
					Status:     trip.Active,
					StartedAt:  time.Now(),
				}

				tx.EXPECT().Do(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(ctx context.Context) error) error {
					return fn(ctx)
				})
				repo.EXPECT().GetByIDForUpdate(gomock.Any(), testUUID).Return(activeTrip, nil)
				repo.EXPECT().Save(gomock.Any(), activeTrip).Return(saveErr)
			},
			wantErr: saveErr,
		},
		{
			name: "failed to get trip after successful transaction",
			setup: func(repo *MocktripFinisher, tx *MocktxManager, pub *MocktripEventPublisher) {
				activeTrip := &trip.Trip{Id: testUUID, Status: trip.Active, StartedAt: time.Now()}

				tx.EXPECT().Do(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(ctx context.Context) error) error {
					return fn(ctx)
				})
				repo.EXPECT().GetByIDForUpdate(gomock.Any(), testUUID).Return(activeTrip, nil)
				repo.EXPECT().Save(gomock.Any(), activeTrip).Return(nil)
				repo.EXPECT().GetByID(gomock.Any(), testUUID).Return(nil, getErr)
			},
			wantErr: getErr,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRepo := NewMocktripFinisher(ctrl)
			mockTx := NewMocktxManager(ctrl)
			mockPub := NewMocktripEventPublisher(ctrl)

			tt.setup(mockRepo, mockTx, mockPub)

			us := finish.NewFinishUseCase(mockRepo, mockTx, slog.Default(), noop.NewMeterProvider().Meter("test"), mockPub)

			result, err := us.FinishTrip(ctx, testUUID)

			if tt.wantErr != nil {
				require.Error(t, err)
				assert.ErrorIs(t, err, tt.wantErr)
				assert.Nil(t, result)
			} else {
				require.NoError(t, err)
				require.NotNil(t, result)
				assert.Equal(t, tt.wantStatus, result.Status)
				assert.Equal(t, testUUID, result.Id)
			}
		})
	}
}
