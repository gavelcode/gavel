package coverage_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/language"
)

func TestTwentyNineOfFiftyLinesIsExactlyFiftyEightPercent(t *testing.T) {
	content, err := coverage.NewContent(50, 29, nil)
	require.NoError(t, err)
	patch, err := coverage.NewPatchContent(29, 50)
	require.NoError(t, err)
	goLanguage, err := language.NewLanguage("go")
	require.NoError(t, err)
	stats, err := coverage.NewLanguageStats(goLanguage, 50, 29)
	require.NoError(t, err)

	assert.Equal(t, 58.0, content.Percent())
	assert.Equal(t, 58.0, patch.Percent())
	assert.Equal(t, 58.0, stats.Percent())
}
