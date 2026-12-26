package deactivateuser_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/application/deactivateuser"
	"github.com/usegavel/gavel/core/shared/domain/failure"
)

func TestNewRefusesAnIdThatIsNotAUUID(t *testing.T) {
	occurredAt := time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name  string
		field string
		build func(bad string) error
	}{
		{name: "tenant id", field: "tenant id", build: func(bad string) error {
			_, err := deactivateuser.NewCommand(bad, uuid.NewString(), occurredAt)
			if err != nil {
				return fmt.Errorf("build the message: %w", err)
			}
			return nil
		}},
		{name: "user id", field: "user id", build: func(bad string) error {
			_, err := deactivateuser.NewCommand(uuid.NewString(), bad, occurredAt)
			if err != nil {
				return fmt.Errorf("build the message: %w", err)
			}
			return nil
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.build("not-a-uuid")
			require.ErrorIs(t, err, deactivateuser.ErrInvalidCommand)
			assert.Equal(t, failure.Validation, failure.Of(err))
			assert.Contains(t, err.Error(), tc.field+":")
		})
	}
}
