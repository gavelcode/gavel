package database

import (
	"fmt"

	"github.com/usegavel/gavel/core/platform/domain/failure"
)

type UnreadableError struct {
	what  string
	cause error
}

func Unreadable(what string, cause error) UnreadableError {
	return UnreadableError{what: what, cause: cause}
}

func (e UnreadableError) Error() string {
	return fmt.Sprintf("stored %s cannot be read: %v", e.what, e.cause)
}

func (e UnreadableError) Kind() failure.Kind { return failure.Internal }

func (e UnreadableError) Unwrap() error { return e.cause }
