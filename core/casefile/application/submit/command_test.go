package submit_test

import (
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/application/submit"
)

func TestNewCommandRejectsEmptyCommitSHA(t *testing.T) {
	_, err := submit.NewCommand("tenant-1", "proj-1", "", "main", nil, finalize.Reported{Tests: "not_run"}, nil, false, false, time.Now())
	assert.ErrorIs(t, err, submit.ErrInvalidCommand)
}

func TestNewCommandRejectsEmptyBranch(t *testing.T) {
	_, err := submit.NewCommand("tenant-1", "proj-1", "sha123", "", nil, finalize.Reported{Tests: "not_run"}, nil, false, false, time.Now())
	assert.ErrorIs(t, err, submit.ErrInvalidCommand)
}
