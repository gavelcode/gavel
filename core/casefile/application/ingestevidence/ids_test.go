package ingestevidence_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
)

func TestNewCommandRefusesATenantThatIsNotAUuid(t *testing.T) {
	_, err := ingestevidence.NewCommand("not-a-uuid", uuid.NewString(), []evidencedto.Evidence{{}})

	require.ErrorIs(t, err, ingestevidence.ErrInvalidCommand)
	assert.Contains(t, err.Error(), "tenant id")
}

func TestNewCommandRefusesACaseFileThatIsNotAUuid(t *testing.T) {
	_, err := ingestevidence.NewCommand(uuid.NewString(), "not-a-uuid", []evidencedto.Evidence{{}})

	require.ErrorIs(t, err, ingestevidence.ErrInvalidCommand)
	assert.Contains(t, err.Error(), "case file id")
}
