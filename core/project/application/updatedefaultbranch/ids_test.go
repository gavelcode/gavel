package updatedefaultbranch_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/application/updatedefaultbranch"
)

func TestNewCommandRefusesATenantThatIsNotAUuid(t *testing.T) {
	_, err := updatedefaultbranch.NewCommand("not-a-uuid", uuid.NewString(), "main")

	require.ErrorIs(t, err, updatedefaultbranch.ErrInvalidCommand)
	assert.Contains(t, err.Error(), "tenant id")
}

func TestNewCommandRefusesAProjectThatIsNotAUuid(t *testing.T) {
	_, err := updatedefaultbranch.NewCommand(uuid.NewString(), "not-a-uuid", "main")

	require.ErrorIs(t, err, updatedefaultbranch.ErrInvalidCommand)
	assert.Contains(t, err.Error(), "project id")
}
