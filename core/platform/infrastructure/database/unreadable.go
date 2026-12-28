package database

import (
	"fmt"

	"github.com/usegavel/gavel/core/platform/domain/failure"
)

type unreadableError struct {
	what  string
	cause error
}

func Unreadable(what string, cause error) error {
	return &unreadableError{what: what, cause: cause}
}

func (e *unreadableError) Error() string {
	return fmt.Sprintf("stored %s cannot be read: %v", e.what, e.cause)
}

func (e *unreadableError) Kind() failure.Kind { return failure.Internal }

func (e *unreadableError) Unwrap() error { return e.cause }
