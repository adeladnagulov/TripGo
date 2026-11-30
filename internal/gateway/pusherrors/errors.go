package pusherrors

import (
	"errors"
	"fmt"
)

var (
	ErrPushClient      = errors.New("push service client error")
	ErrPushServer      = errors.New("push service server error")
	ErrPushRateLimited = errors.New("push service rate limited")
)

// ErrPushHTTP
type ErrPushHTTP struct {
	StatusCode int
	Kind       error
}

func NewErrPushHTTP(code int, kind error) error {
	return ErrPushHTTP{
		StatusCode: code,
		Kind:       kind,
	}
}

func (e ErrPushHTTP) Error() string {
	return fmt.Sprintf(
		"push service returned status %d",
		e.StatusCode,
	)
}

func (e ErrPushHTTP) Unwrap() error {
	return e.Kind
}
