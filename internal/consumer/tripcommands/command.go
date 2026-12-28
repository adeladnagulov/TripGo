package tripcommands

import "time"

type CreateTripCommand struct {
	CommandID string `json:"command_id"`
	UserID    string `json:"user_id"`
	DriverID  string `json:"driver_id"`

	StartPoint *Coordinates `json:"start_point"`
	EndPoint   *Coordinates `json:"end_point"`

	Price    *int64     `json:"price"`
	IssuedAt *time.Time `json:"issued_at"`
}

type Coordinates struct {
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
}
