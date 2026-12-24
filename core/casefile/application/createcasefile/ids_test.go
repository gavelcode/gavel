package createcasefile_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
)

func TestNewCommandRefusesATenantThatIsNotAUuid(t *testing.T) {
	_, err := createcasefile.NewCommand("not-a-uuid", uuid.NewString(), "sha", "main", time.Now())

	require.ErrorIs(t, err, createcasefile.ErrInvalidCommand)
	assert.Contains(t, err.Error(), "tenant id")
}

func TestNewCommandRefusesAProjectThatIsNotAUuid(t *testing.T) {
	_, err := createcasefile.NewCommand(uuid.NewString(), "not-a-uuid", "sha", "main", time.Now())

	require.ErrorIs(t, err, createcasefile.ErrInvalidCommand)
	assert.Contains(t, err.Error(), "project id")
}
