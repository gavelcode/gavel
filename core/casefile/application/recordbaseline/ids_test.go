package recordbaseline_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/recordbaseline"
)

func TestNewCommandRefusesATenantThatIsNotAUuid(t *testing.T) {
	_, err := recordbaseline.NewCommand("not-a-uuid", uuid.NewString())

	require.ErrorIs(t, err, recordbaseline.ErrInvalidCommand)
	assert.Contains(t, err.Error(), "tenant id")
}

func TestNewCommandRefusesACaseFileThatIsNotAUuid(t *testing.T) {
	_, err := recordbaseline.NewCommand(uuid.NewString(), "not-a-uuid")

	require.ErrorIs(t, err, recordbaseline.ErrInvalidCommand)
	assert.Contains(t, err.Error(), "case file id")
}
