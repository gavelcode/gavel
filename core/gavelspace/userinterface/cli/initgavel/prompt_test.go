package initgavel_test

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/userinterface/cli/initgavel"
)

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

func promptsAnswered(typed string) (*initgavel.Prompts, *bytes.Buffer) {
	shown := &bytes.Buffer{}
	catalog := offered{"go": {"golangci-lint", "archtest"}, "zig": {"zlint"}}
	return initgavel.NewPrompts(catalog, initgavel.WithLineTerminal(iotest.OneByteReader(strings.NewReader(typed)), shown)), shown
}

func TestProjectNameAsksAgainWhenTheAnswerIsBlank(t *testing.T) {
	prompts, shown := promptsAnswered("\n   \nbackend\n")

	name, err := prompts.ProjectName("workspace")

	require.NoError(t, err)
	assert.Equal(t, "backend", name)
	assert.Contains(t, shown.String(), "project name is required")
}

func TestProjectsRefuseAPatternThatIsNotABazelPattern(t *testing.T) {
	prompts, shown := promptsAnswered("backend\nserver/...\n//server/...\n1\n0\nn\n")

	projects, err := prompts.Projects()

	require.NoError(t, err)
	require.Len(t, projects, 1)
	assert.Equal(t, "backend", projects[0].Name)
	assert.Equal(t, "//server/...", projects[0].Pattern)
	assert.Contains(t, shown.String(), "bazel pattern")
}

func TestProjectsOfferTheLanguagesOfTheCatalogWithTheirTools(t *testing.T) {
	prompts, shown := promptsAnswered("backend\n//server/...\n2\n0\nn\n")

	projects, err := prompts.Projects()

	require.NoError(t, err)
	require.Len(t, projects, 1)
	assert.Equal(t, []string{"zig"}, projects[0].Languages)
	assert.Contains(t, shown.String(), "go (golangci-lint, archtest)")
	assert.Contains(t, shown.String(), "zig (zlint)")
}

func TestNewPromptsPanicsWithoutTheCatalog(t *testing.T) {
	assert.Panics(t, func() { initgavel.NewPrompts(nil) })
}
