package finalize_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/application/finalize"
)

func TestNewCommandRejectsEmptyCaseFileID(t *testing.T) {
	_, err := finalize.NewCommand(testTenant.String(), "", finalize.Reported{Tests: "not_run"})
	assert.ErrorIs(t, err, finalize.ErrInvalidCommand)
}
