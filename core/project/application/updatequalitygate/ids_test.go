package updatequalitygate_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/application/gateinput"
	"github.com/usegavel/gavel/core/project/application/updatequalitygate"
)

func TestNewCommandRefusesATenantThatIsNotAUuid(t *testing.T) {
	_, err := updatequalitygate.NewCommand("not-a-uuid", uuid.NewString(), gateinput.Input{})

	require.ErrorIs(t, err, updatequalitygate.ErrInvalidCommand)
	assert.Contains(t, err.Error(), "tenant id")
}

func TestNewCommandRefusesAProjectThatIsNotAUuid(t *testing.T) {
	_, err := updatequalitygate.NewCommand(uuid.NewString(), "not-a-uuid", gateinput.Input{})

	require.ErrorIs(t, err, updatequalitygate.ErrInvalidCommand)
	assert.Contains(t, err.Error(), "project id")
}
