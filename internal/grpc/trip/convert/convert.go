package convert

import (
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/adeladnagulov/TripGo/internal/domain/trip"
	tripv1 "github.com/adeladnagulov/TripGo/internal/generated/trip/v1"
)

func ToProtoTrip(t *trip.Trip) *tripv1.Trip {
	if t == nil {
		return nil
	}
	return &tripv1.Trip{
		Id:             t.Id.String(),
		UserId:         t.UserId.String(),
		DriverId:       t.DriverId.String(),
		StartPoint:     toProtoCoordinates(&t.StartPoint),
		EndPoint:       toProtoCoordinates(&t.EndPoint),
		Price:          t.Price,
		Status:         toProtoStatus(t.Status),
		StartedAt:      timeToProto(t.StartedAt),
		FinishedAt:     timePtrToProto(t.FinishedAt),
		LastPositionAt: timePtrToProto(t.LastPositionAt),
	}
}

func toProtoCoordinates(c *trip.Coordinates) *tripv1.Coordinates {
	if c == nil {
		return nil
	}
	return &tripv1.Coordinates{
		Latitude:  c.Lat,
		Longitude: c.Lon,
	}
}

func toProtoStatus(s trip.Status) tripv1.TripStatus {
	switch s {
	case trip.Active:
		return tripv1.TripStatus_TRIP_STATUS_ACTIVE
	case trip.Completed:
		return tripv1.TripStatus_TRIP_STATUS_COMPLETED
	default:
		return tripv1.TripStatus_TRIP_STATUS_UNSPECIFIED
	}
}

func timeToProto(value time.Time) *timestamppb.Timestamp {
	if value.IsZero() {
		return nil
	}
	return timestamppb.New(value)
}

func timePtrToProto(value *time.Time) *timestamppb.Timestamp {
	if value == nil || value.IsZero() {
		return nil
	}
	return timestamppb.New(*value)
}

func TimeFromProto(value *timestamppb.Timestamp) (time.Time, error) {
	if value == nil {
		return time.Time{}, fmt.Errorf("timestamp is required")
	}

	if err := value.CheckValid(); err != nil {
		return time.Time{}, fmt.Errorf("invalid protobuf timestamp: %w", err)
	}

	return value.AsTime(), nil
}

func ToProtoPosition(p trip.TripPosition) *tripv1.Position {
	return &tripv1.Position{
		Id:          p.Id,
		TripId:      p.TripId.String(),
		Coordinates: toProtoCoordinates(&p.Coordinates),
		RecordedAt:  timeToProto(p.RecordedAt),
	}
}

func ToProtoPositions(positions *trip.TripPositionsResponse) *tripv1.ListPositionsResponse {
	if positions == nil {
		return nil
	}

	result := make([]*tripv1.Position, 0, len(positions.Positions))

	for _, position := range positions.Positions {
		result = append(result, ToProtoPosition(position))
	}

	return &tripv1.ListPositionsResponse{
		Positions: result,
	}
}

func FromProtoCoordinates(
	c *tripv1.Coordinates,
	field string,
) (trip.Coordinates, error) {
	if c == nil {
		return trip.Coordinates{}, fmt.Errorf("%s is required", field)
	}

	if math.IsNaN(c.Latitude) || math.IsInf(c.Latitude, 0) ||
		c.Latitude < -90 || c.Latitude > 90 {
		return trip.Coordinates{}, fmt.Errorf("%s.latitude is invalid", field)
	}

	if math.IsNaN(c.Longitude) || math.IsInf(c.Longitude, 0) ||
		c.Longitude < -180 || c.Longitude > 180 {
		return trip.Coordinates{}, fmt.Errorf("%s.longitude is invalid", field)
	}

	return trip.Coordinates{
		Lat: c.Latitude,
		Lon: c.Longitude,
	}, nil
}

func ParseUUID(value, field string) (uuid.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil {
		return uuid.Nil, fmt.Errorf("%s must be a valid UUID", field)
	}

	return id, nil
}
