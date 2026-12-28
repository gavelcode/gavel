package initgavel

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateNotBlank_Empty(t *testing.T) {
	validate := validateNotBlank("project name")
	err := validate("")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "project name is required")
}

func TestValidateNotBlank_Whitespace(t *testing.T) {
	validate := validateNotBlank("field")
	err := validate("   ")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "field is required")
}

func TestValidateNotBlank_Valid(t *testing.T) {
	validate := validateNotBlank("field")
	err := validate("some-value")
	require.NoError(t, err)
}

func TestValidatePattern_RefusesWhatTheDomainRefuses(t *testing.T) {
	for _, pattern := range []string{"not-a-pattern", "server/...", "//", " "} {
		require.Error(t, validatePattern(pattern), pattern)
	}
	for _, pattern := range []string{"//server/...", "//web:all", "//..."} {
		require.NoError(t, validatePattern(pattern), pattern)
	}
}

type offered map[string][]string

func (o offered) Languages() []string {
	languages := make([]string, 0, len(o))
	for language := range o {
		languages = append(languages, language)
	}
	slices.Sort(languages)
	return languages
}

func (o offered) ToolsForLanguage(language string) []string { return o[language] }

func TestLanguageOptionsAreTheLanguagesOfTheCatalogWithTheirTools(t *testing.T) {
	options := languageOptions(offered{"go": {"golangci-lint", "archtest"}, "zig": {"zlint"}})

	require.Len(t, options, 2)
	assert.Equal(t, "go (golangci-lint, archtest)", options[0].Key)
	assert.Equal(t, "go", options[0].Value)
	assert.Equal(t, "zig (zlint)", options[1].Key)
	assert.Equal(t, "zig", options[1].Value)
}

func TestNewPromptsPanicsWithoutTheCatalog(t *testing.T) {
	assert.Panics(t, func() { NewPrompts(nil) })
}
