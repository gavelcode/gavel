package coverage_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
)

func TestNewLanguage_IsTrimmedAndLowerCase(t *testing.T) {
	assert.Equal(t, "typescript", coverage.NewLanguage("  TypeScript ").String())
}

func TestNewLanguage_NothingKnownIsTheZeroLanguage(t *testing.T) {
	assert.True(t, coverage.NewLanguage("").IsZero())
	assert.True(t, coverage.NewLanguage("   ").IsZero())
	assert.False(t, coverage.NewLanguage("go").IsZero())
}

func TestLanguage_TwoSpellingsOfOneLanguageAreEqual(t *testing.T) {
	assert.Equal(t, coverage.NewLanguage("Go"), coverage.NewLanguage(" go"))
}

func TestLanguage_CoversItself(t *testing.T) {
	assert.True(t, coverage.NewLanguage("go").Covers(coverage.NewLanguage("GO")))
}

func TestLanguage_TypescriptCoversJavascriptButNotTheOtherWay(t *testing.T) {
	typescript, javascript := coverage.NewLanguage("typescript"), coverage.NewLanguage("javascript")
	assert.True(t, typescript.Covers(javascript))
	assert.False(t, javascript.Covers(typescript))
}

func TestLanguage_DoesNotCoverAnother(t *testing.T) {
	assert.False(t, coverage.NewLanguage("rust").Covers(coverage.NewLanguage("go")))
}

func TestLanguage_NothingKnownCoversNothingAndIsCoveredByNothing(t *testing.T) {
	zero, goLang := coverage.NewLanguage(""), coverage.NewLanguage("go")
	assert.False(t, zero.Covers(zero))
	assert.False(t, zero.Covers(goLang))
	assert.False(t, goLang.Covers(zero))
}

func TestLanguagesOf_KeepsWhatIsKnown(t *testing.T) {
	assert.Equal(t,
		[]coverage.Language{coverage.NewLanguage("go"), coverage.NewLanguage("rust")},
		coverage.LanguagesOf([]string{"Go", " ", "rust"}),
	)
}
