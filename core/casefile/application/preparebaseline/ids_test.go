package preparebaseline_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/preparebaseline"
)

func TestNewCommandRefusesATenantThatIsNotAUuid(t *testing.T) {
	_, err := preparebaseline.NewCommand("not-a-uuid", []preparebaseline.ProjectInput{{ID: uuid.NewString(), Key: "core", Name: "core"}})

	require.ErrorIs(t, err, preparebaseline.ErrInvalidCommand)
	assert.Contains(t, err.Error(), "tenant id")
}
