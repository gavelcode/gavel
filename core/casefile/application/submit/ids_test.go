package submit_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/submit"
)

func TestNewCommandRefusesATenantThatIsNotAUuid(t *testing.T) {
	_, err := submit.NewCommand("not-a-uuid", uuid.NewString(), "sha", "main", nil, finalize.Reported{Tests: "not_run"}, nil, false, false, time.Now())

	require.ErrorIs(t, err, submit.ErrInvalidCommand)
	assert.Contains(t, err.Error(), "tenant id")
}

func TestNewCommandRefusesAProjectThatIsNotAUuid(t *testing.T) {
	_, err := submit.NewCommand(uuid.NewString(), "not-a-uuid", "sha", "main", nil, finalize.Reported{Tests: "not_run"}, nil, false, false, time.Now())

	require.ErrorIs(t, err, submit.ErrInvalidCommand)
	assert.Contains(t, err.Error(), "project id")
}
