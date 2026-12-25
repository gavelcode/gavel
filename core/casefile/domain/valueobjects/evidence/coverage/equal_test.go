package coverage_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/language"
)

func statsOf(t *testing.T, name string, total, covered int) coverage.LanguageStats {
	t.Helper()
	lang, err := language.NewLanguage(name)
	require.NoError(t, err)
	stats, err := coverage.NewLanguageStats(lang, total, covered)
	require.NoError(t, err)
	return stats
}

func coverageContent(t *testing.T, total, covered int, byLanguage []coverage.LanguageStats, opts ...coverage.ContentOption) coverage.Content {
	t.Helper()
	content, err := coverage.NewContent(total, covered, byLanguage, opts...)
	require.NoError(t, err)
	return content
}

func TestContentIsEqualToAnotherThatSaysTheSameInTheSameOrder(t *testing.T) {
	languages := []coverage.LanguageStats{statsOf(t, "go", 10, 5), statsOf(t, "java", 20, 10)}

	assert.True(t, coverageContent(t, 30, 15, languages, coverage.Untested("a.go")).Equal(coverageContent(t, 30, 15, languages, coverage.Untested("a.go"))))
	assert.True(t, coverageContent(t, 0, 0, nil).Equal(coverageContent(t, 0, 0, []coverage.LanguageStats{})))
}

func TestContentIsNotEqualWhenAnyValueDiffers(t *testing.T) {
	languages := []coverage.LanguageStats{statsOf(t, "go", 10, 5)}
	original := coverageContent(t, 10, 5, languages, coverage.Untested("a.go"))

	assert.False(t, original.Equal(coverageContent(t, 11, 5, languages, coverage.Untested("a.go"))))
	assert.False(t, original.Equal(coverageContent(t, 10, 6, languages, coverage.Untested("a.go"))))
	assert.False(t, original.Equal(coverageContent(t, 10, 5, []coverage.LanguageStats{statsOf(t, "java", 10, 5)}, coverage.Untested("a.go"))))
	assert.False(t, original.Equal(coverageContent(t, 10, 5, []coverage.LanguageStats{statsOf(t, "go", 10, 4)}, coverage.Untested("a.go"))))
	assert.False(t, original.Equal(coverageContent(t, 10, 5, languages, coverage.Untested("b.go"))))
	assert.False(t, original.Equal(coverageContent(t, 10, 5, languages)))
}

func TestContentIsNotEqualWhenTheLanguagesComeInAnotherOrder(t *testing.T) {
	first, second := statsOf(t, "go", 10, 5), statsOf(t, "java", 20, 10)

	assert.False(t, coverageContent(t, 30, 15, []coverage.LanguageStats{first, second}).Equal(coverageContent(t, 30, 15, []coverage.LanguageStats{second, first})))
}

func TestContentIsNotEqualToContentOfAnotherType(t *testing.T) {
	other, err := architecture.NewContent(nil)
	require.NoError(t, err)
	patch, err := coverage.NewPatchContent(0, 0)
	require.NoError(t, err)

	assert.False(t, coverageContent(t, 0, 0, nil).Equal(other))
	assert.False(t, coverageContent(t, 0, 0, nil).Equal(patch))
}

func TestPatchContentIsEqualToAnotherThatSaysTheSame(t *testing.T) {
	made := func(covered, coverable int, opts ...coverage.PatchOption) coverage.PatchContent {
		content, err := coverage.NewPatchContent(covered, coverable, opts...)
		require.NoError(t, err)
		return content
	}
	original := made(4, 5, coverage.NotMeasured("a.go"))

	assert.True(t, original.Equal(made(4, 5, coverage.NotMeasured("a.go"))))
	assert.False(t, original.Equal(made(3, 5, coverage.NotMeasured("a.go"))))
	assert.False(t, original.Equal(made(4, 6, coverage.NotMeasured("a.go"))))
	assert.False(t, original.Equal(made(4, 5, coverage.NotMeasured("b.go"))))
	assert.False(t, original.Equal(made(4, 5)))
	assert.False(t, original.Equal(coverageContent(t, 5, 4, nil)))
}
