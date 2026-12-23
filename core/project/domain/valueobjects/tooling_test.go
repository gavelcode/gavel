package valueobjects_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/language"
)

func toolingBridge(t *testing.T, name string) valueobjects.Bridge {
	t.Helper()
	bridge, err := valueobjects.NewBridge(name, "//tools/lint:"+name+".bzl%"+name, "."+name+".sarif", nil)
	require.NoError(t, err)
	return bridge
}

func toolingLanguage(t *testing.T, name string) language.Language {
	t.Helper()
	lang, err := language.NewLanguage(name)
	require.NoError(t, err)
	return lang
}

func TestNewToolingKeepsEveryPart(t *testing.T) {
	selection := map[string][]string{"go": {"golangci-lint"}}

	tooling, err := valueobjects.NewTooling(
		[]language.Language{toolingLanguage(t, "go")}, selection, []valueobjects.Bridge{toolingBridge(t, "shellcheck")},
	)

	require.NoError(t, err)
	assert.Equal(t, []language.Language{toolingLanguage(t, "go")}, tooling.Languages())
	assert.Equal(t, selection, tooling.Selection())
	require.Len(t, tooling.Bridges(), 1)
	assert.Equal(t, "shellcheck", tooling.Bridges()[0].Name())
}

func TestZeroToolingIsEmpty(t *testing.T) {
	tooling := valueobjects.Tooling{}

	assert.Empty(t, tooling.Languages())
	assert.Empty(t, tooling.Selection())
	assert.Empty(t, tooling.Bridges())
}

func TestNewToolingRejectsDuplicateBridgeNames(t *testing.T) {
	_, err := valueobjects.NewTooling(nil, nil, []valueobjects.Bridge{toolingBridge(t, "shellcheck"), toolingBridge(t, "shellcheck")})

	require.Error(t, err)
	require.ErrorIs(t, err, valueobjects.ErrInvalidBridge)
	assert.Contains(t, err.Error(), `duplicate bridge name "shellcheck"`)
}

func TestNewToolingRejectsBridgeClashingWithSelectedTool(t *testing.T) {
	_, err := valueobjects.NewTooling(nil, map[string][]string{"go": {"golangci-lint"}}, []valueobjects.Bridge{toolingBridge(t, "golangci-lint")})

	require.Error(t, err)
	require.ErrorIs(t, err, valueobjects.ErrInvalidBridge)
	assert.Contains(t, err.Error(), `bridge name "golangci-lint" clashes with the catalog tool of the same name in this project's tooling`)
}

func TestToolingCopiesInputsOnTheWayIn(t *testing.T) {
	languages := []language.Language{toolingLanguage(t, "go")}
	selection := map[string][]string{"go": {"golangci-lint"}}
	bridges := []valueobjects.Bridge{toolingBridge(t, "shellcheck")}
	tooling, err := valueobjects.NewTooling(languages, selection, bridges)
	require.NoError(t, err)

	languages[0] = toolingLanguage(t, "java")
	selection["go"][0] = "tampered"
	selection["java"] = []string{"pmd"}
	bridges[0] = toolingBridge(t, "tampered")

	assert.Equal(t, []language.Language{toolingLanguage(t, "go")}, tooling.Languages())
	assert.Equal(t, map[string][]string{"go": {"golangci-lint"}}, tooling.Selection())
	assert.Equal(t, "shellcheck", tooling.Bridges()[0].Name())
}

func TestToolingCopiesOutputsOnTheWayOut(t *testing.T) {
	tooling, err := valueobjects.NewTooling(
		[]language.Language{toolingLanguage(t, "go")}, map[string][]string{"go": {"golangci-lint"}}, []valueobjects.Bridge{toolingBridge(t, "shellcheck")},
	)
	require.NoError(t, err)

	tooling.Languages()[0] = toolingLanguage(t, "java")
	tooling.Selection()["go"][0] = "tampered"
	tooling.Bridges()[0] = toolingBridge(t, "tampered")

	assert.Equal(t, []language.Language{toolingLanguage(t, "go")}, tooling.Languages())
	assert.Equal(t, map[string][]string{"go": {"golangci-lint"}}, tooling.Selection())
	assert.Equal(t, "shellcheck", tooling.Bridges()[0].Name())
}

func TestToolingForLanguagesKeepsSelectionAndBridges(t *testing.T) {
	original, err := valueobjects.NewTooling(
		[]language.Language{toolingLanguage(t, "go")}, map[string][]string{"go": {"golangci-lint"}}, []valueobjects.Bridge{toolingBridge(t, "shellcheck")},
	)
	require.NoError(t, err)

	other := original.ForLanguages([]language.Language{toolingLanguage(t, "java")})

	assert.Equal(t, []language.Language{toolingLanguage(t, "java")}, other.Languages())
	assert.Equal(t, original.Selection(), other.Selection())
	require.Len(t, other.Bridges(), 1)
	assert.Equal(t, "shellcheck", other.Bridges()[0].Name())
	assert.Equal(t, []language.Language{toolingLanguage(t, "go")}, original.Languages())
}

func TestToolingForLanguagesCopiesTheInput(t *testing.T) {
	languages := []language.Language{toolingLanguage(t, "java")}
	other := valueobjects.Tooling{}.ForLanguages(languages)

	languages[0] = toolingLanguage(t, "go")

	assert.Equal(t, []language.Language{toolingLanguage(t, "java")}, other.Languages())
}

func TestNewToolingKeepsTheFirstAppearanceOfARepeatedLanguage(t *testing.T) {
	tooling, err := valueobjects.NewTooling(
		[]language.Language{toolingLanguage(t, "go"), toolingLanguage(t, "java"), toolingLanguage(t, "Go")}, nil, nil,
	)

	require.NoError(t, err)
	assert.Equal(t, []language.Language{toolingLanguage(t, "go"), toolingLanguage(t, "java")}, tooling.Languages())
}

func TestForLanguagesKeepsTheFirstAppearanceOfARepeatedLanguage(t *testing.T) {
	tooling, err := valueobjects.NewTooling(nil, nil, nil)
	require.NoError(t, err)

	changed := tooling.ForLanguages([]language.Language{toolingLanguage(t, "java"), toolingLanguage(t, "go"), toolingLanguage(t, "JAVA")})

	assert.Equal(t, []language.Language{toolingLanguage(t, "java"), toolingLanguage(t, "go")}, changed.Languages())
}
