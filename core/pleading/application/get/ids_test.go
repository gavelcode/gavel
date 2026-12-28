package get_test

import (
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/pleading/application/get"
)

func TestNewRefusesAnIdThatIsNotAUUID(t *testing.T) {
	validID := uuid.NewString()
	tests := []struct {
		name  string
		field string
		build func(invalidID string) error
	}{
		{name: "tenant id", field: "tenant id", build: func(invalidID string) error {
			_, err := get.NewQuery(invalidID, validID)
			if err != nil {
				return fmt.Errorf("build the message: %w", err)
			}
			return nil
		}},
		{name: "pleading id", field: "pleading id", build: func(invalidID string) error {
			_, err := get.NewQuery(validID, invalidID)
			if err != nil {
				return fmt.Errorf("build the message: %w", err)
			}
			return nil
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.build("not-a-uuid")
			require.ErrorIs(t, err, get.ErrInvalidQuery)
			assert.Equal(t, failure.Validation, failure.Of(err))
			assert.Contains(t, err.Error(), tc.field+":")
		})
	}
}
