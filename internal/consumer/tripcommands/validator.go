package tripcommands

import (
	"fmt"
	"math"

	"github.com/google/uuid"

	"github.com/adeladnagulov/TripGo/internal/domain/trip"
)

func (c *CreateTripCommand) ToDomain() (
	uuid.UUID,
	trip.TripData,
	error,
) {
	if c == nil {
		return uuid.Nil, trip.TripData{}, fmt.Errorf("command is nil")
	}

	commandID, err := uuid.Parse(c.CommandID)
	if err != nil {
		return uuid.Nil, trip.TripData{}, fmt.Errorf("invalid command_id: %w", err)
	}

	userID, err := uuid.Parse(c.UserID)
	if err != nil {
		return uuid.Nil, trip.TripData{}, fmt.Errorf("invalid user_id: %w", err)
	}

	driverID, err := uuid.Parse(c.DriverID)
	if err != nil {
		return uuid.Nil, trip.TripData{}, fmt.Errorf("invalid driver_id: %w", err)
	}

	startPoint, err := validateCoordinates(c.StartPoint, "start_point")
	if err != nil {
		return uuid.Nil, trip.TripData{}, err
	}

	endPoint, err := validateCoordinates(c.EndPoint, "end_point")
	if err != nil {
		return uuid.Nil, trip.TripData{}, err
	}

	if c.Price == nil {
		return uuid.Nil, trip.TripData{}, fmt.Errorf("price is required")
	}

	if *c.Price < 0 {
		return uuid.Nil, trip.TripData{}, fmt.Errorf("price must be non-negative")
	}

	if c.IssuedAt == nil || c.IssuedAt.IsZero() {
		return uuid.Nil, trip.TripData{}, fmt.Errorf("issued_at is required")
	}

	_, offset := c.IssuedAt.Zone()
	if offset != 0 {
		return uuid.Nil, trip.TripData{}, fmt.Errorf("issued_at must be UTC")
	}

	data := trip.TripData{
		UserId:     userID,
		DriverId:   driverID,
		StartPoint: startPoint,
		EndPoint:   endPoint,
		Price:      *c.Price,
	}

	return commandID, data, nil
}

func validateCoordinates(
	coordinates *Coordinates,
	field string,
) (trip.Coordinates, error) {
	if coordinates == nil {
		return trip.Coordinates{}, fmt.Errorf("%s is required", field)
	}

	if coordinates.Latitude == nil {
		return trip.Coordinates{}, fmt.Errorf("%s.latitude is required", field)
	}

	if coordinates.Longitude == nil {
		return trip.Coordinates{}, fmt.Errorf("%s.longitude is required", field)
	}

	lat := *coordinates.Latitude
	lon := *coordinates.Longitude

	if math.IsNaN(lat) || math.IsInf(lat, 0) || lat < -90 || lat > 90 {
		return trip.Coordinates{}, fmt.Errorf("%s.latitude is invalid", field)
	}

	if math.IsNaN(lon) || math.IsInf(lon, 0) || lon < -180 || lon > 180 {
		return trip.Coordinates{}, fmt.Errorf("%s.longitude is invalid", field)
	}

	return trip.Coordinates{
		Lat: lat,
		Lon: lon,
	}, nil
}
