package decorators

import (
	"errors"
	"fmt"
)

var (
	ErrKeystoneAuthFailed    = errors.New("keystone auth failed")
	ErrKeystoneAuthForbidden = errors.New("keystone auth forbidden")
)

type HTTPStatusCodeError struct {
	StatusCode int
}

func (e HTTPStatusCodeError) Error() string {
	return fmt.Sprintf("invalid status code: %d", e.StatusCode)
}
