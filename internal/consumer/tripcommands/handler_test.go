package tripcommands_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/adeladnagulov/TripGo/internal/consumer/tripcommands"
	"github.com/adeladnagulov/TripGo/internal/domain/trip"
	"github.com/adeladnagulov/TripGo/internal/usecase/trip/create_command"
)

func TestHandler_Handle_ValidCommand(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	ctx := context.Background()

	commandID := uuid.New()
	userID := uuid.New()
	driverID := uuid.New()

	issuedAt := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)

	validPayload := map[string]any{
		"command_id": commandID.String(),
		"user_id":    userID.String(),
		"driver_id":  driverID.String(),
		"start_point": map[string]float64{
			"latitude":  55.75,
			"longitude": 37.61,
		},
		"end_point": map[string]float64{
			"latitude":  59.93,
			"longitude": 30.33,
		},
		"price":     1500,
		"issued_at": issuedAt.Format(time.RFC3339),
	}

	payloadBytes, err := json.Marshal(validPayload)
	require.NoError(t, err, "Ошибка маршалинга тестовых данных")

	mockUC := NewMockcommandExecutor(ctrl)

	mockUC.EXPECT().
		Execute(ctx, commandID, gomock.AssignableToTypeOf(trip.TripData{})).
		Return(create_command.ResultCreated, nil).
		Times(1)

	handler := tripcommands.NewHandler(mockUC)
	result, err := handler.Handle(ctx, payloadBytes)

	require.NoError(t, err, "Handle не должен возвращать ошибку для валидной команды")
	assert.Equal(t, create_command.ResultCreated, result, "Ожидаемый результат - успешное создание")
}
