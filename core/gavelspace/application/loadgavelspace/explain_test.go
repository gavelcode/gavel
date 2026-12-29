package loadgavelspace_test

import (
	"errors"
	"fmt"
	"io/fs"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
)

func missingDeclaration(path string) error {
	read := &fs.PathError{Op: "open", Path: path, Err: fs.ErrNotExist}
	return fmt.Errorf("load workspace: %w", loadgavelspace.NewDeclarationError(path, fmt.Errorf("read gavel config: %s: %w", path, read)))
}

func TestExplain_AWorkspaceWithoutADeclarationIsNotDeclaredAndSaysHowToDeclareIt(t *testing.T) {
	err := missingDeclaration("/repo/.gavel/gavel.yaml")

	explained, ok := loadgavelspace.Explain("/repo", "", fmt.Errorf("open the workspace: %w", err))

	require.True(t, ok)
	assert.Equal(t, ".gavel/gavel.yaml not found: this workspace is not declared; run gavel init to create it", explained)
}

func TestExplain_ADeclarationNamedWithConfigIsCreatedWithConfig(t *testing.T) {
	err := missingDeclaration("/repo/ci/gavel.yaml")

	explained, ok := loadgavelspace.Explain("/repo", "ci/gavel.yaml", err)

	require.True(t, ok)
	assert.Equal(t, "ci/gavel.yaml not found: this workspace is not declared; run gavel init --config=ci/gavel.yaml to create it", explained)
}

func TestExplain_ADeclarationThatCannotBeUsedSaysItsReasonOnce(t *testing.T) {
	cause := fmt.Errorf("%w: projects[0] %q: boom", loadgavelspace.ErrInvalidDeclaration, "api")
	err := fmt.Errorf("open the workspace: load workspace: %w", loadgavelspace.NewDeclarationError("/repo/.gavel/gavel.yaml", cause))

	explained, ok := loadgavelspace.Explain("/repo", "", err)

	require.True(t, ok)
	assert.Equal(t, `.gavel/gavel.yaml cannot be used: projects[0] "api": boom`, explained)
}

func TestExplain_AnythingElseIsNotExplained(t *testing.T) {
	for _, err := range []error{
		errors.New("load workspace: --server: boom"),
		fmt.Errorf("open the workspace: read another file: %w", fs.ErrNotExist),
	} {
		_, ok := loadgavelspace.Explain("/repo", "", err)

		assert.False(t, ok, err)
	}
}

func TestExplain_AProjectNotDeclaredIsSaidWithoutTheNamesOfTheQuery(t *testing.T) {
	err := fmt.Errorf("open the workspace: %w: project %q is not declared; the declared projects are: core", loadgavelspace.ErrInvalidQuery, "nope")

	explained, ok := loadgavelspace.Explain("/repo", "", err)

	require.True(t, ok)
	assert.Equal(t, `project "nope" is not declared; the declared projects are: core`, explained)
}
