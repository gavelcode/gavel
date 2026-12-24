package adoptinitialgate_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/application/adoptinitialgate"
	"github.com/usegavel/gavel/core/project/application/gateinput"
)

func TestNewCommandRefusesATenantThatIsNotAUuid(t *testing.T) {
	_, err := adoptinitialgate.NewCommand("not-a-uuid", uuid.NewString(), gateinput.Input{})

	require.ErrorIs(t, err, adoptinitialgate.ErrInvalidCommand)
	assert.Contains(t, err.Error(), "tenant id")
}

func TestNewCommandRefusesAProjectThatIsNotAUuid(t *testing.T) {
	_, err := adoptinitialgate.NewCommand(uuid.NewString(), "not-a-uuid", gateinput.Input{})

	require.ErrorIs(t, err, adoptinitialgate.ErrInvalidCommand)
	assert.Contains(t, err.Error(), "project id")
}
