package convert

import (
	"math"
	"testing"
	"time"

	"github.com/adeladnagulov/TripGo/internal/domain/trip"
	tripv1 "github.com/adeladnagulov/TripGo/internal/generated/trip/v1"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestToProtoTrip(t *testing.T) {
	id := uuid.New()
	userID := uuid.New()
	driverID := uuid.New()
	ts := time.Date(2026, 12, 7, 10, 30, 0, 123456789, time.UTC)
	zero := time.Time{}

	tests := []struct {
		name  string
		input *trip.Trip
		want  *tripv1.Trip
	}{
		{
			name:  "nil returns nil",
			input: nil,
			want:  nil,
		},
		{
			name: "full trip, active",
			input: &trip.Trip{
				Id:             id,
				UserId:         userID,
				DriverId:       driverID,
				StartPoint:     trip.Coordinates{Lat: 55.75, Lon: 37.61},
				EndPoint:       trip.Coordinates{Lat: 59.93, Lon: 30.33},
				Price:          1500,
				Status:         trip.Active,
				StartedAt:      ts,
				FinishedAt:     nil,
				LastPositionAt: &ts,
			},
			want: &tripv1.Trip{
				Id:             id.String(),
				UserId:         userID.String(),
				DriverId:       driverID.String(),
				StartPoint:     &tripv1.Coordinates{Latitude: 55.75, Longitude: 37.61},
				EndPoint:       &tripv1.Coordinates{Latitude: 59.93, Longitude: 30.33},
				Price:          1500,
				Status:         tripv1.TripStatus_TRIP_STATUS_ACTIVE,
				StartedAt:      timestamppb.New(ts),
				FinishedAt:     nil,
				LastPositionAt: timestamppb.New(ts),
			},
		},
		{
			name: "completed trip with finished_at",
			input: &trip.Trip{
				Id:         id,
				UserId:     userID,
				DriverId:   driverID,
				Status:     trip.Completed,
				StartedAt:  ts,
				FinishedAt: &ts,
			},
			want: &tripv1.Trip{
				Id:         id.String(),
				UserId:     userID.String(),
				DriverId:   driverID.String(),
				StartPoint: &tripv1.Coordinates{},
				EndPoint:   &tripv1.Coordinates{},
				Status:     tripv1.TripStatus_TRIP_STATUS_COMPLETED,
				StartedAt:  timestamppb.New(ts),
				FinishedAt: timestamppb.New(ts),
			},
		},
		{
			name: "zero value time becomes nil",
			input: &trip.Trip{
				Id:        id,
				StartedAt: zero,
			},
			want: &tripv1.Trip{
				Id:         id.String(),
				UserId:     uuid.Nil.String(),
				DriverId:   uuid.Nil.String(),
				StartPoint: &tripv1.Coordinates{},
				EndPoint:   &tripv1.Coordinates{},
				Status:     tripv1.TripStatus_TRIP_STATUS_UNSPECIFIED,
				StartedAt:  nil,
			},
		},
		{
			name: "pointer to zero time becomes nil",
			input: &trip.Trip{
				Id:             id,
				StartedAt:      ts,
				FinishedAt:     &zero,
				LastPositionAt: &zero,
			},
			want: &tripv1.Trip{
				Id:             id.String(),
				UserId:         uuid.Nil.String(),
				DriverId:       uuid.Nil.String(),
				StartPoint:     &tripv1.Coordinates{},
				EndPoint:       &tripv1.Coordinates{},
				Status:         tripv1.TripStatus_TRIP_STATUS_UNSPECIFIED,
				StartedAt:      timestamppb.New(ts),
				FinishedAt:     nil,
				LastPositionAt: nil,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ToProtoTrip(tt.input)

			if tt.want == nil {
				assert.Nil(t, got)
				return
			}
			require.NotNil(t, got)
			assert.True(t, proto.Equal(tt.want, got),
				"want:\n%v\ngot:\n%v", tt.want, got)
		})
	}
}

func Test_toProtoCoordinates(t *testing.T) {
	t.Run("nil returns nil", func(t *testing.T) {
		assert.Nil(t, toProtoCoordinates(nil))
	})

	t.Run("zero coordinates", func(t *testing.T) {
		got := toProtoCoordinates(&trip.Coordinates{})
		require.NotNil(t, got)
		assert.Equal(t, 0.0, got.Latitude)
		assert.Equal(t, 0.0, got.Longitude)
	})

	t.Run("values are mapped lat->latitude lon->longitude", func(t *testing.T) {
		got := toProtoCoordinates(&trip.Coordinates{Lat: 12.34, Lon: 56.78})
		require.NotNil(t, got)
		assert.Equal(t, 12.34, got.Latitude)
		assert.Equal(t, 56.78, got.Longitude)
	})
}

func TestFromProtoCoordinates(t *testing.T) {
	tests := []struct {
		name    string
		input   *tripv1.Coordinates
		want    trip.Coordinates
		wantErr string
	}{
		{
			name:    "nil is required error",
			input:   nil,
			wantErr: "start_point is required",
		},
		{
			name:  "valid",
			input: &tripv1.Coordinates{Latitude: 55.75, Longitude: 37.61},
			want:  trip.Coordinates{Lat: 55.75, Lon: 37.61},
		},
		{
			name:  "zero coordinates are valid",
			input: &tripv1.Coordinates{},
			want:  trip.Coordinates{},
		},
		{
			name:  "boundary values are valid",
			input: &tripv1.Coordinates{Latitude: -90, Longitude: 180},
			want:  trip.Coordinates{Lat: -90, Lon: 180},
		},
		{
			name:    "latitude NaN",
			input:   &tripv1.Coordinates{Latitude: math.NaN(), Longitude: 0},
			wantErr: "start_point.latitude is invalid",
		},
		{
			name:    "latitude +Inf",
			input:   &tripv1.Coordinates{Latitude: math.Inf(1), Longitude: 0},
			wantErr: "start_point.latitude is invalid",
		},
		{
			name:    "latitude -Inf",
			input:   &tripv1.Coordinates{Latitude: math.Inf(-1), Longitude: 0},
			wantErr: "start_point.latitude is invalid",
		},
		{
			name:    "latitude too big",
			input:   &tripv1.Coordinates{Latitude: 90.0001, Longitude: 0},
			wantErr: "start_point.latitude is invalid",
		},
		{
			name:    "latitude too small",
			input:   &tripv1.Coordinates{Latitude: -90.0001, Longitude: 0},
			wantErr: "start_point.latitude is invalid",
		},
		{
			name:    "longitude NaN",
			input:   &tripv1.Coordinates{Latitude: 0, Longitude: math.NaN()},
			wantErr: "start_point.longitude is invalid",
		},
		{
			name:    "longitude +Inf",
			input:   &tripv1.Coordinates{Latitude: 0, Longitude: math.Inf(1)},
			wantErr: "start_point.longitude is invalid",
		},
		{
			name:    "longitude too big",
			input:   &tripv1.Coordinates{Latitude: 0, Longitude: 180.0001},
			wantErr: "start_point.longitude is invalid",
		},
		{
			name:    "longitude too small",
			input:   &tripv1.Coordinates{Latitude: 0, Longitude: -180.0001},
			wantErr: "start_point.longitude is invalid",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := FromProtoCoordinates(tt.input, "start_point")

			if tt.wantErr != "" {
				require.Error(t, err)
				assert.EqualError(t, err, tt.wantErr)
				assert.Equal(t, trip.Coordinates{}, got, "при ошибке возвращаем zero value")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func Test_toProtoStatus(t *testing.T) {
	tests := []struct {
		name  string
		input trip.Status
		want  tripv1.TripStatus
	}{
		{"active", trip.Active, tripv1.TripStatus_TRIP_STATUS_ACTIVE},
		{"completed", trip.Completed, tripv1.TripStatus_TRIP_STATUS_COMPLETED},
		{"unknown falls back to unspecified", trip.Status("unknown"), tripv1.TripStatus_TRIP_STATUS_UNSPECIFIED},
		{"empty falls back to unspecified", trip.Status(""), tripv1.TripStatus_TRIP_STATUS_UNSPECIFIED},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, toProtoStatus(tt.input))
		})
	}
}

func Test_timeToProto(t *testing.T) {
	ts := time.Date(2026, 12, 7, 10, 30, 0, 123456789, time.UTC)

	t.Run("zero time returns nil", func(t *testing.T) {
		assert.Nil(t, timeToProto(time.Time{}))
	})

	t.Run("valid time", func(t *testing.T) {
		got := timeToProto(ts)
		require.NotNil(t, got)
		require.NoError(t, got.CheckValid())
		assert.True(t, ts.Equal(got.AsTime()))
		assert.Equal(t, int64(123456789), int64(got.Nanos), "наносекунды не теряются")
	})
}

func Test_timePtrToProto(t *testing.T) {
	ts := time.Date(2026, 12, 7, 10, 30, 0, 0, time.UTC)
	zero := time.Time{}

	t.Run("nil pointer returns nil", func(t *testing.T) {
		assert.Nil(t, timePtrToProto(nil))
	})

	t.Run("pointer to zero time returns nil", func(t *testing.T) {
		assert.Nil(t, timePtrToProto(&zero))
	})

	t.Run("valid pointer", func(t *testing.T) {
		got := timePtrToProto(&ts)
		require.NotNil(t, got)
		assert.True(t, ts.Equal(got.AsTime()))
	})
}

func TestTimeFromProto(t *testing.T) {
	ts := time.Date(2026, 12, 7, 10, 30, 0, 123456789, time.UTC)

	tests := []struct {
		name    string
		input   *timestamppb.Timestamp
		want    time.Time
		wantErr bool
	}{
		{
			name:    "nil returns error",
			input:   nil,
			want:    time.Time{},
			wantErr: true,
		},
		{
			name:    "invalid nanos returns error",
			input:   &timestamppb.Timestamp{Seconds: 0, Nanos: -1},
			want:    time.Time{},
			wantErr: true,
		},
		{
			name:    "out of range seconds returns error",
			input:   &timestamppb.Timestamp{Seconds: 253402300800, Nanos: 0},
			want:    time.Time{},
			wantErr: true,
		},
		{
			name:  "valid timestamp",
			input: timestamppb.New(ts),
			want:  ts,
		},
		{
			name:  "zero timestamp is epoch, not zero time",
			input: &timestamppb.Timestamp{Seconds: 0, Nanos: 0},
			want:  time.Unix(0, 0).UTC(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := TimeFromProto(tt.input)

			if tt.wantErr {
				require.Error(t, err)
				assert.True(t, got.IsZero(), "при ошибке возвращаем zero time")
				return
			}
			require.NoError(t, err)
			assert.True(t, tt.want.Equal(got), "want %v, got %v", tt.want, got)
		})
	}
}

func TestToProtoPosition(t *testing.T) {
	tripID := uuid.New()
	ts := time.Date(2026, 12, 7, 10, 30, 0, 0, time.UTC)

	t.Run("full position", func(t *testing.T) {
		got := ToProtoPosition(trip.TripPosition{
			Id:          42,
			TripId:      tripID,
			Coordinates: trip.Coordinates{Lat: 55.75, Lon: 37.61},
			RecordedAt:  ts,
		})

		want := &tripv1.Position{
			Id:          42,
			TripId:      tripID.String(),
			Coordinates: &tripv1.Coordinates{Latitude: 55.75, Longitude: 37.61},
			RecordedAt:  timestamppb.New(ts),
		}
		require.NotNil(t, got)
		assert.True(t, proto.Equal(want, got))
	})

	t.Run("zero recorded_at becomes nil", func(t *testing.T) {
		got := ToProtoPosition(trip.TripPosition{Id: 1, TripId: tripID})
		require.NotNil(t, got)
		assert.Nil(t, got.RecordedAt)
		assert.NotNil(t, got.Coordinates, "координаты всегда не nil, т.к. в домене это value")
	})

	t.Run("nil uuid becomes zero uuid string", func(t *testing.T) {
		got := ToProtoPosition(trip.TripPosition{})
		require.NotNil(t, got)
		assert.Equal(t, uuid.Nil.String(), got.TripId)
	})
}

func TestToProtoPositions(t *testing.T) {
	tripID := uuid.New()
	ts := time.Date(2026, 12, 7, 10, 30, 0, 0, time.UTC)

	t.Run("nil returns nil", func(t *testing.T) {
		assert.Nil(t, ToProtoPositions(nil))
	})

	t.Run("nil slice returns empty non-nil slice", func(t *testing.T) {
		got := ToProtoPositions(&trip.TripPositionsResponse{Positions: nil})
		require.NotNil(t, got)
		assert.NotNil(t, got.Positions)
		assert.Empty(t, got.Positions)
	})

	t.Run("empty slice returns empty slice", func(t *testing.T) {
		got := ToProtoPositions(&trip.TripPositionsResponse{Positions: []trip.TripPosition{}})
		require.NotNil(t, got)
		assert.Empty(t, got.Positions)
	})

	t.Run("order is preserved", func(t *testing.T) {
		got := ToProtoPositions(&trip.TripPositionsResponse{
			Positions: []trip.TripPosition{
				{Id: 1, TripId: tripID, RecordedAt: ts},
				{Id: 2, TripId: tripID}, // zero time -> nil
			},
		})
		require.NotNil(t, got)
		require.Len(t, got.Positions, 2)
		assert.Equal(t, int64(1), got.Positions[0].Id)
		assert.NotNil(t, got.Positions[0].RecordedAt)
		assert.Equal(t, int64(2), got.Positions[1].Id)
		assert.Nil(t, got.Positions[1].RecordedAt)
	})
}

func TestParseUUID(t *testing.T) {
	valid := uuid.New()

	tests := []struct {
		name    string
		value   string
		want    uuid.UUID
		wantErr string
	}{
		{name: "valid", value: valid.String(), want: valid},
		{name: "empty", value: "", wantErr: "trip_id must be a valid UUID"},
		{name: "garbage", value: "not-a-uuid", wantErr: "trip_id must be a valid UUID"},
		{name: "too short", value: "123", wantErr: "trip_id must be a valid UUID"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseUUID(tt.value, "trip_id")

			if tt.wantErr != "" {
				require.Error(t, err)
				assert.EqualError(t, err, tt.wantErr)
				assert.Equal(t, uuid.Nil, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestRoundTrip_Coordinates(t *testing.T) {
	original := trip.Coordinates{Lat: -33.86, Lon: 151.20}

	pb := toProtoCoordinates(&original)
	require.NotNil(t, pb)

	back, err := FromProtoCoordinates(pb, "coordinates")
	require.NoError(t, err)
	assert.Equal(t, original, back)
}

func TestRoundTrip_Time(t *testing.T) {
	original := time.Date(2026, 12, 7, 10, 30, 0, 123456789, time.UTC)

	pb := timeToProto(original)
	require.NotNil(t, pb)

	back, err := TimeFromProto(pb)
	require.NoError(t, err)
	assert.True(t, original.Equal(back))
	assert.Equal(t, original.Nanosecond(), back.Nanosecond())
}

func TestRoundTrip_ZeroTimeIsLostByDesign(t *testing.T) {
	pb := timeToProto(time.Time{})
	require.Nil(t, pb)

	back, err := TimeFromProto(pb)
	require.Error(t, err)
	assert.True(t, back.IsZero())
}
