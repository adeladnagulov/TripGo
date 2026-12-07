package create_command_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/metric/noop"
	"go.uber.org/mock/gomock"

	"github.com/adeladnagulov/TripGo/internal/domain/trip"
	"github.com/adeladnagulov/TripGo/internal/usecase/trip/create_command"
)

func TestCreateCommandUseCase_Execute(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	ctx := context.Background()
	commandID := uuid.New()
	driverID := uuid.New()
	userID := uuid.New()
	tripID := uuid.New()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	meter := noop.NewMeterProvider().Meter("test")

	testData := trip.TripData{
		UserId:   userID,
		DriverId: driverID,
		Price:    1500,
	}

	dbErr := errors.New("database connection lost")

	tests := []struct {
		name           string
		setup          func(repo *MockprocessedCommandsRepository, creator *MocktripCreator, tm *MocktxManager)
		wantResult     create_command.Result
		wantErrIs      error
		wantErrContain string
	}{
		{
			name: "success: new command processed",
			setup: func(repo *MockprocessedCommandsRepository, creator *MocktripCreator, tm *MocktxManager) {
				tm.EXPECT().Do(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(ctx context.Context) error) error {
					return fn(ctx)
				})
				repo.EXPECT().Exists(gomock.Any(), commandID).Return(false, nil)
				creator.EXPECT().CreateTrip(gomock.Any(), gomock.Any()).Return(&trip.Trip{Id: tripID}, nil)
				repo.EXPECT().Insert(gomock.Any(), commandID, tripID).Return(true, nil)
			},
			wantResult: create_command.ResultCreated,
		},
		{
			name: "duplicate: fast path (already exists)",
			setup: func(repo *MockprocessedCommandsRepository, creator *MocktripCreator, tm *MocktxManager) {
				tm.EXPECT().Do(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(ctx context.Context) error) error {
					return fn(ctx)
				})
				repo.EXPECT().Exists(gomock.Any(), commandID).Return(true, nil)
			},
			wantResult: create_command.ResultDuplicate,
		},
		{
			name: "duplicate: race condition (ON CONFLICT DO NOTHING)",
			setup: func(repo *MockprocessedCommandsRepository, creator *MocktripCreator, tm *MocktxManager) {
				tm.EXPECT().Do(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(ctx context.Context) error) error {
					return fn(ctx)
				})
				repo.EXPECT().Exists(gomock.Any(), commandID).Return(false, nil)
				creator.EXPECT().CreateTrip(gomock.Any(), gomock.Any()).Return(&trip.Trip{Id: tripID}, nil)
				repo.EXPECT().Insert(gomock.Any(), commandID, tripID).Return(false, nil)
			},
			wantResult: create_command.ResultDuplicate,
		},
		{
			name: "error: failed to check existence",
			setup: func(repo *MockprocessedCommandsRepository, creator *MocktripCreator, tm *MocktxManager) {
				tm.EXPECT().Do(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(ctx context.Context) error) error {
					return fn(ctx)
				})
				repo.EXPECT().Exists(gomock.Any(), commandID).Return(false, dbErr)
			},
			wantErrIs: dbErr,
		},
		{
			name: "error: failed to create trip (e.g., driver busy)",
			setup: func(repo *MockprocessedCommandsRepository, creator *MocktripCreator, tm *MocktxManager) {
				tm.EXPECT().Do(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(ctx context.Context) error) error {
					return fn(ctx)
				})
				repo.EXPECT().Exists(gomock.Any(), commandID).Return(false, nil)
				creator.EXPECT().CreateTrip(gomock.Any(), gomock.Any()).Return(nil, trip.ErrDriverBusy)
			},
			wantErrIs: trip.ErrDriverBusy,
		},
		{
			name: "error: create trip returned nil without error",
			setup: func(repo *MockprocessedCommandsRepository, creator *MocktripCreator, tm *MocktxManager) {
				tm.EXPECT().Do(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(ctx context.Context) error) error {
					return fn(ctx)
				})
				repo.EXPECT().Exists(gomock.Any(), commandID).Return(false, nil)
				creator.EXPECT().CreateTrip(gomock.Any(), gomock.Any()).Return(nil, nil)
			},
			wantErrContain: "create trip returned nil",
		},
		{
			name: "error: failed to insert processed command",
			setup: func(repo *MockprocessedCommandsRepository, creator *MocktripCreator, tm *MocktxManager) {
				tm.EXPECT().Do(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(ctx context.Context) error) error {
					return fn(ctx)
				})
				repo.EXPECT().Exists(gomock.Any(), commandID).Return(false, nil)
				creator.EXPECT().CreateTrip(gomock.Any(), gomock.Any()).Return(&trip.Trip{Id: tripID}, nil)
				repo.EXPECT().Insert(gomock.Any(), commandID, tripID).Return(false, dbErr)
			},
			wantErrIs: dbErr,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRepo := NewMockprocessedCommandsRepository(ctrl)
			mockCreator := NewMocktripCreator(ctrl)
			mockTm := NewMocktxManager(ctrl)

			tt.setup(mockRepo, mockCreator, mockTm)

			uc := create_command.NewCreateCommandUseCase(mockRepo, mockCreator, mockTm, logger, meter)

			result, err := uc.Execute(ctx, commandID, testData)

			if tt.wantErrIs != nil || tt.wantErrContain != "" {
				require.Error(t, err)
				if tt.wantErrIs != nil {
					assert.ErrorIs(t, err, tt.wantErrIs)
				}
				if tt.wantErrContain != "" {
					assert.ErrorContains(t, err, tt.wantErrContain)
				}
				assert.Equal(t, create_command.Result(""), result)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tt.wantResult, result)
			}
		})
	}
}
