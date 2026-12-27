package checkpattern_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/application/checkpattern"
)

func TestNewPatternAcceptsWhatTheDomainAcceptsAndTrimsIt(t *testing.T) {
	pattern, err := checkpattern.NewPattern("  //server/...  ")

	require.NoError(t, err)
	assert.Equal(t, "//server/...", pattern.String())
}

func TestNewPatternRefusesWhatTheDomainRefuses(t *testing.T) {
	for _, raw := range []string{"", "  ", "server", "//a b/...", "//x\n/..."} {
		_, err := checkpattern.NewPattern(raw)
		require.ErrorIs(t, err, checkpattern.ErrInvalidPattern, "%q", raw)
	}
}
