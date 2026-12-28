package postgres

import (
	"fmt"

	"github.com/usegavel/gavel/core/platform/domain/failure"
)

type storedProjectError struct {
	projectID string
	cause     error
}

func unreadable(projectID string, cause error) error {
	return &storedProjectError{projectID: projectID, cause: cause}
}

func (e *storedProjectError) Error() string {
	return fmt.Sprintf("stored project %s cannot be read: %v", e.projectID, e.cause)
}

func (e *storedProjectError) Kind() failure.Kind { return failure.Internal }

func (e *storedProjectError) Unwrap() error { return e.cause }
