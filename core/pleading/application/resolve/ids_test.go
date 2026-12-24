package resolve_test

import (
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/pleading/application/resolve"
	"github.com/usegavel/gavel/core/shared/domain/failure"
)

func TestNewRefusesAnIdThatIsNotAUUID(t *testing.T) {
	validID := uuid.NewString()
	tests := []struct {
		name  string
		field string
		build func(invalidID string) error
	}{
		{name: "tenant id", field: "tenant id", build: func(invalidID string) error {
			_, err := resolve.NewCommand(invalidID, validID, "merged")
			if err != nil {
				return fmt.Errorf("build the message: %w", err)
			}
			return nil
		}},
		{name: "pleading id", field: "pleading id", build: func(invalidID string) error {
			_, err := resolve.NewCommand(validID, invalidID, "merged")
			if err != nil {
				return fmt.Errorf("build the message: %w", err)
			}
			return nil
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.build("not-a-uuid")
			require.ErrorIs(t, err, resolve.ErrInvalidCommand)
			assert.Equal(t, failure.Validation, failure.Of(err))
			assert.Contains(t, err.Error(), tc.field+":")
		})
	}
}
