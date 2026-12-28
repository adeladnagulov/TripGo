package tripcommands

import "fmt"

const (
	ReasonDecode     = "decode_error"
	ReasonValidation = "validation_error"
	ReasonProcessing = "processing_error"
)

type ProcessingError struct {
	Reason string
	Err    error
}

func (e *ProcessingError) Error() string {
	return fmt.Sprintf("%s: %v", e.Reason, e.Err)
}

func (e *ProcessingError) Unwrap() error {
	return e.Err
}
