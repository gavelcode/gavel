package revoketoken_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/revoketoken"
	"github.com/usegavel/gavel/core/platform/domain/failure"
)

func TestNewRefusesAnIdThatIsNotAUUID(t *testing.T) {
	good := uuid.NewString()
	occurredAt := time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name  string
		field string
		build func(bad string) error
	}{
		{name: "token id", field: "token id", build: func(bad string) error {
			_, err := revoketoken.NewCommand(bad, good, occurredAt)
			if err != nil {
				return fmt.Errorf("build the message: %w", err)
			}
			return nil
		}},
		{name: "caller user id", field: "caller user id", build: func(bad string) error {
			_, err := revoketoken.NewCommand(good, bad, occurredAt)
			if err != nil {
				return fmt.Errorf("build the message: %w", err)
			}
			return nil
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.build("not-a-uuid")
			require.ErrorIs(t, err, revoketoken.ErrInvalidCommand)
			assert.Equal(t, failure.Validation, failure.Of(err))
			assert.Contains(t, err.Error(), tc.field+":")
		})
	}
}
