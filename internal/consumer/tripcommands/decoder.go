package tripcommands

import (
	"encoding/json"
	"fmt"
)

func decodeCommand(payload []byte) (*CreateTripCommand, error) {
	var command CreateTripCommand

	if err := json.Unmarshal(payload, &command); err != nil {
		return nil, fmt.Errorf("decode create trip command: %w", err)
	}

	return &command, nil
}
