package valueobjects_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/platform/domain/failure"
)

func TestNewSourcePathKeepsTheCleanForm(t *testing.T) {
	cases := map[string]string{
		"b.go":             "b.go",
		"./b.go":           "b.go",
		"a/../b.go":        "b.go",
		"src//pkg/./x.go":  "src/pkg/x.go",
		"src/pkg/lib.go":   "src/pkg/lib.go",
		"café/ñandú.go":    "café/ñandú.go",
		"dir with space/a": "dir with space/a",
	}
	for raw, want := range cases {
		path, err := valueobjects.NewSourcePath(raw)

		require.NoError(t, err, raw)
		assert.Equal(t, want, path.String(), raw)
		assert.False(t, path.IsZero())
	}
}

func TestSourcePathsThatNameOneFileAreEqual(t *testing.T) {
	plain, err := valueobjects.NewSourcePath("b.go")
	require.NoError(t, err)
	dotted, err := valueobjects.NewSourcePath("./b.go")
	require.NoError(t, err)
	other, err := valueobjects.NewSourcePath("c.go")
	require.NoError(t, err)

	assert.True(t, plain.Equal(dotted))
	assert.False(t, plain.Equal(other))
	assert.True(t, valueobjects.SourcePath{}.IsZero())
}

func TestNewSourcePathRefusesWhatIsNotAFileInsideTheRepository(t *testing.T) {
	refused := []string{
		"", "   ", ".", "./", "/etc/passwd", "../secret", "..", "a/../../b", "a/..",
		"a\nb.go", "a\x00b.go", "a\tb.go", "a\x1b[31m.go", "a\u202eb.go",
		strings.Repeat("x", 1025),
	}
	for _, raw := range refused {
		path, err := valueobjects.NewSourcePath(raw)

		require.ErrorIs(t, err, valueobjects.ErrInvalidSourcePath, "%q", raw)
		assert.Equal(t, failure.Validation, failure.Of(err))
		assert.True(t, path.IsZero())
	}
}

func TestNewSourcePathAcceptsTheLongestPathTheStoreKeeps(t *testing.T) {
	raw := strings.Repeat("x", 1024)

	path, err := valueobjects.NewSourcePath(raw)

	require.NoError(t, err)
	assert.Equal(t, raw, path.String())
}
