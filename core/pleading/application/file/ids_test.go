package file_test

import (
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/pleading/application/file"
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
			_, err := file.NewCommand(invalidID, validID, 1, "t", "p", "s", "d", "x")
			if err != nil {
				return fmt.Errorf("build the message: %w", err)
			}
			return nil
		}},
		{name: "project id", field: "project id", build: func(invalidID string) error {
			_, err := file.NewCommand(validID, invalidID, 1, "t", "p", "s", "d", "x")
			if err != nil {
				return fmt.Errorf("build the message: %w", err)
			}
			return nil
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.build("not-a-uuid")
			require.ErrorIs(t, err, file.ErrInvalidCommand)
			assert.Equal(t, failure.Validation, failure.Of(err))
			assert.Contains(t, err.Error(), tc.field+":")
		})
	}
}
