package trip

import (
	"fmt"
	"time"

	"github.com/adeladnagulov/TripGo/internal/domain/trip"
	tripv1 "github.com/adeladnagulov/TripGo/internal/generated/trip/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func toProtoTrip(t *trip.Trip) *tripv1.Trip {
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
	if value.IsZero() || value == nil {
		return nil
	}
	return timestamppb.New(*value)
}

func timeFromProto(value *timestamppb.Timestamp) (time.Time, error) {
	if value == nil {
		return time.Time{}, nil
	}

	if err := value.CheckValid(); err != nil {
		return time.Time{}, fmt.Errorf("invalid protobuf timestamp: %w", err)
	}

	return value.AsTime(), nil
}

func toProtoPosition(p trip.TripPosition) *tripv1.Position {
	return &tripv1.Position{
		Id:          p.Id,
		TripId:      p.TripId.String(),
		Coordinates: toProtoCoordinates(&p.Coordinates),
		RecordedAt:  timeToProto(p.RecordedAt),
	}
}

func toProtoPositions(positions *trip.TripPositionsResponse) []*tripv1.Position {
	if positions == nil {
		return []*tripv1.Position{}
	}

	result := make([]*tripv1.Position, 0, len(positions.Positions))

	for _, position := range positions.Positions {
		result = append(result, toProtoPosition(position))
	}

	return result
}
