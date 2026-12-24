package sourcefile_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/shared/domain/failure"
	"github.com/usegavel/gavel/core/supporting/application/sourcefile"
)

func TestNotFoundErrorsAreNotFound(t *testing.T) {
	assert.Equal(t, failure.NotFound, failure.Of(sourcefile.ErrProjectNotFound))
	assert.Equal(t, failure.NotFound, failure.Of(sourcefile.ErrSourceNotFound))
}
