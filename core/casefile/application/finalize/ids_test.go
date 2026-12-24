package finalize_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/finalize"
)

func TestNewCommandRefusesATenantThatIsNotAUuid(t *testing.T) {
	_, err := finalize.NewCommand("not-a-uuid", uuid.NewString(), finalize.Reported{Tests: "not_run"})

	require.ErrorIs(t, err, finalize.ErrInvalidCommand)
	assert.Contains(t, err.Error(), "tenant id")
}

func TestNewCommandRefusesACaseFileThatIsNotAUuid(t *testing.T) {
	_, err := finalize.NewCommand(uuid.NewString(), "not-a-uuid", finalize.Reported{Tests: "not_run"})

	require.ErrorIs(t, err, finalize.ErrInvalidCommand)
	assert.Contains(t, err.Error(), "case file id")
}
