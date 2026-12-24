package sourcefile_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/shared/domain/failure"
	"github.com/usegavel/gavel/core/supporting/application/sourcefile"
)

func TestNewPathAcceptsARelativeRepositoryPath(t *testing.T) {
	for _, raw := range []string{"main.go", "src/pkg/lib.go", "a/../b.go", "./x.go"} {
		path, err := sourcefile.NewPath(raw)

		require.NoError(t, err, raw)
		assert.Equal(t, raw, path.String())
	}
}

func TestNewPathRefusesWhatLeavesTheRepository(t *testing.T) {
	for _, raw := range []string{"", "/etc/passwd", "../secret", "..", "a/../../b"} {
		_, err := sourcefile.NewPath(raw)

		require.ErrorIs(t, err, sourcefile.ErrUnsafePath, raw)
		assert.Equal(t, failure.Validation, failure.Of(err))
	}
}

func TestPathKnowsItsContentType(t *testing.T) {
	cases := map[string]string{
		"a.json":  "application/json; charset=utf-8",
		"a.HTML":  "text/plain; charset=utf-8",
		"a.htm":   "text/plain; charset=utf-8",
		"a.svg":   "text/plain; charset=utf-8",
		"main.go": "text/plain; charset=utf-8",
		"noext":   "text/plain; charset=utf-8",
	}
	for raw, want := range cases {
		path, err := sourcefile.NewPath(raw)
		require.NoError(t, err)

		assert.Equal(t, want, path.ContentType(), raw)
	}
}
