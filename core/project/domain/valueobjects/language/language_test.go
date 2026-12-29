package language_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/domain/valueobjects/language"
)

func TestNewLanguage(t *testing.T) {
	lang, err := language.NewLanguage("java")

	require.NoError(t, err)
	assert.Equal(t, "java", lang.String())
}

func TestNewLanguageEmptyRejected(t *testing.T) {
	_, err := language.NewLanguage("")

	require.Error(t, err)
	assert.ErrorIs(t, err, language.ErrInvalidLanguage)
}

func TestNewLanguageNormalizesToLowercase(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{name: "capitalized", input: "Java", expected: "java"},
		{name: "uppercase", input: "GO", expected: "go"},
		{name: "mixed case", input: "TypeScript", expected: "typescript"},
		{name: "leading space", input: " go", expected: "go"},
		{name: "surrounding whitespace", input: "\tGo \n", expected: "go"},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			lang, err := language.NewLanguage(tcase.input)

			require.NoError(t, err)
			assert.Equal(t, tcase.expected, lang.String())
		})
	}
}

func TestLanguageString(t *testing.T) {
	lang, err := language.NewLanguage("python")

	require.NoError(t, err)
	assert.Equal(t, "python", lang.String())
}

func TestLanguageEqualityAfterNormalization(t *testing.T) {
	java, err := language.NewLanguage("Java")
	require.NoError(t, err)

	normalized, err := language.NewLanguage("java")
	require.NoError(t, err)

	assert.Equal(t, java, normalized)
}

func TestLanguageEqual(t *testing.T) {
	goLanguage, err := language.NewLanguage("go")
	require.NoError(t, err)
	goUpperCase, err := language.NewLanguage("GO")
	require.NoError(t, err)
	pythonLanguage, err := language.NewLanguage("python")
	require.NoError(t, err)

	assert.True(t, goLanguage.Equal(goUpperCase), "equality ignores original casing")
	assert.False(t, goLanguage.Equal(pythonLanguage))
	assert.False(t, goLanguage.Equal(language.Language{}))
}

func TestNewLanguageRefusesWhatIsNotPrintable(t *testing.T) {
	for _, input := range []string{"go\x00", "g\x00o", "g\no", "g\to", "go\xff", "py\x1bthon"} {
		t.Run(input, func(t *testing.T) {
			lang, err := language.NewLanguage(input)

			require.Error(t, err)
			require.ErrorIs(t, err, language.ErrInvalidLanguage)
			assert.True(t, lang.IsZero())
		})
	}
}

func TestNewLanguageAcceptsNamesWithAccentsAndSpaces(t *testing.T) {
	for _, input := range []string{"go\n", "می\u200cخواهم", "👨\u200d👩\u200d👧", "c++", "objective c", "ñandú", "Gö"} {
		t.Run(input, func(t *testing.T) {
			_, err := language.NewLanguage(input)

			require.NoError(t, err)
		})
	}
}
