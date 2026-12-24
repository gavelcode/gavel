package updatelanguages_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/application/updatelanguages"
)

func TestNewCommandRefusesATenantThatIsNotAUuid(t *testing.T) {
	_, err := updatelanguages.NewCommand("not-a-uuid", uuid.NewString(), nil)

	require.ErrorIs(t, err, updatelanguages.ErrInvalidCommand)
	assert.Contains(t, err.Error(), "tenant id")
}

func TestNewCommandRefusesAProjectThatIsNotAUuid(t *testing.T) {
	_, err := updatelanguages.NewCommand(uuid.NewString(), "not-a-uuid", nil)

	require.ErrorIs(t, err, updatelanguages.ErrInvalidCommand)
	assert.Contains(t, err.Error(), "project id")
}
