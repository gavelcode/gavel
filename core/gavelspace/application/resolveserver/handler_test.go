package resolveserver_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
	"github.com/usegavel/gavel/core/gavelspace/application/resolveserver"
	gavelspacevo "github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/analysisplan"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaredproject"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/workspace"
	"github.com/usegavel/gavel/core/gavelspace/gavelspacetest"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/projecttest"
)

type fakeFinder struct {
	declaration loadgavelspace.Found
	err         error
	asked       []string
}

func (f *fakeFinder) Load(workspace, explicit string) (loadgavelspace.Found, error) {
	f.asked = append(f.asked, workspace+"|"+explicit)
	return f.declaration, f.err
}

func declaring(t *testing.T, address, token string) *fakeFinder {
	t.Helper()
	declared, err := workspace.New(gavelspacetest.Server(t, address, token), nil)
	require.NoError(t, err)
	return &fakeFinder{declaration: loadgavelspace.Found{Declaration: gavelspacetest.Declaration(t, "mono", declared, onlyProject(t))}}
}

func onlyProject(t *testing.T) declaredproject.Project {
	t.Helper()
	pattern := projecttest.TargetPattern(t, "//core/...")
	scope, err := projectvo.NewScope(pattern, nil)
	require.NoError(t, err)
	plan, err := analysisplan.NewPlan(scope, nil, nil, analysisplan.CoverageOptions{})
	require.NoError(t, err)
	project, err := declaredproject.New("core", pattern, nil, nil, plan)
	require.NoError(t, err)
	return project
}

func failing(err error) *fakeFinder { return &fakeFinder{err: err} }

func resolve(t *testing.T, finder resolveserver.Finder, workspace, address, token string) (resolveserver.Result, error) {
	t.Helper()
	query, err := resolveserver.NewQuery(workspace, address, token)
	require.NoError(t, err)
	result, err := resolveserver.NewHandler(finder).Execute(context.Background(), query)
	if err != nil {
		return resolveserver.Result{}, fmt.Errorf("execute: %w", err)
	}
	return result, nil
}

func TestNewHandlerPanicsWithoutAFinder(t *testing.T) {
	assert.PanicsWithValue(t, "resolveserver: finder must not be nil", func() { resolveserver.NewHandler(nil) })
}

func TestExecute_TheServerOfTheFileWithItsToken(t *testing.T) {
	result, err := resolve(t, declaring(t, "https://gavel.dev", "file-token"), "/ws", "", "")

	require.NoError(t, err)
	assert.Equal(t, resolveserver.Result{Address: "https://gavel.dev", Token: "file-token"}, result)
	assert.True(t, result.Configured())
}

func TestExecute_TheTokenGivenGoesWithTheServerOfTheFile(t *testing.T) {
	result, err := resolve(t, declaring(t, "https://gavel.dev", "file-token"), "/ws", "", "hand")

	require.NoError(t, err)
	assert.Equal(t, resolveserver.Result{Address: "https://gavel.dev", Token: "hand"}, result)
}

func TestExecute_TheTokenOfTheFileNeverGoesToAnotherServer(t *testing.T) {
	result, err := resolve(t, declaring(t, "https://gavel.dev", "file-token"), "/ws", "https://other.dev", "")

	require.NoError(t, err)
	assert.Equal(t, resolveserver.Result{Address: "https://other.dev"}, result)
}

func TestExecute_ATokenWithoutAnyServerIsNoServer(t *testing.T) {
	result, err := resolve(t, declaring(t, "", ""), "/ws", "", "hand")

	require.NoError(t, err)
	assert.False(t, result.Configured())
}

func TestExecute_WithoutAWorkspaceOnlyWhatWasGivenCounts(t *testing.T) {
	finder := declaring(t, "https://gavel.dev", "file-token")

	result, err := resolve(t, finder, "", "https://other.dev", "hand")

	require.NoError(t, err)
	assert.Equal(t, resolveserver.Result{Address: "https://other.dev", Token: "hand"}, result)
	assert.Empty(t, finder.asked)
}

func TestExecute_WithoutAWorkspaceNorAServerThereIsNoServer(t *testing.T) {
	finder := declaring(t, "https://gavel.dev", "file-token")

	result, err := resolve(t, finder, "", "", "hand")

	require.NoError(t, err)
	assert.False(t, result.Configured())
	assert.Empty(t, finder.asked)
}

func TestExecute_AFileThatCannotBeReadDoesNotStopAServerGiven(t *testing.T) {
	result, err := resolve(t, failing(errors.New("yaml: broken")), "/ws", "https://other.dev", "hand")

	require.NoError(t, err)
	assert.Equal(t, resolveserver.Result{Address: "https://other.dev", Token: "hand"}, result)
}

func TestExecute_AFileThatCannotBeReadIsTheReasonWhenNoServerWasGiven(t *testing.T) {
	_, err := resolve(t, failing(errors.New("yaml: broken")), "/ws", "", "hand")

	require.ErrorIs(t, err, resolveserver.ErrUnreadableDeclaration)
	assert.EqualError(t, err, "execute: gavel.yaml cannot be read: yaml: broken")
}

func TestExecute_AWorkspaceWithoutAFileHasNoServerToDeclare(t *testing.T) {
	result, err := resolve(t, failing(fs.ErrNotExist), "/ws", "", "hand")

	require.NoError(t, err)
	assert.False(t, result.Configured())
}

func TestExecute_AServerGivenThatIsNotAnAddressIsRefusedWithoutItsSecrets(t *testing.T) {
	for _, finder := range []*fakeFinder{declaring(t, "https://gavel.dev", "file-token"), failing(errors.New("broken"))} {
		_, err := resolve(t, finder, "/ws", "https://user:secret@host", "hand")

		require.ErrorIs(t, err, gavelspacevo.ErrInvalidServer)
		require.EqualError(t, err, "execute: --server: invalid server: the address must not carry a user or a password: the token goes in token")
		assert.NotContains(t, err.Error(), "hand")
	}
}

func TestNewQueryAcceptsNoWorkspace(t *testing.T) {
	_, err := resolveserver.NewQuery("", "", "")

	require.NoError(t, err)
}
