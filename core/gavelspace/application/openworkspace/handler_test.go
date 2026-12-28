package openworkspace_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
	"github.com/usegavel/gavel/core/gavelspace/application/openworkspace"
	"github.com/usegavel/gavel/core/gavelspace/application/registerdeclared"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/analysisplan"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaredproject"
	workspacevo "github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/workspace"
	"github.com/usegavel/gavel/core/gavelspace/gavelspacetest"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/projecttest"
)

type fakeLoader struct {
	result loadgavelspace.Result
	err    error
	query  loadgavelspace.Query
}

func (f *fakeLoader) Execute(_ context.Context, query loadgavelspace.Query) (loadgavelspace.Result, error) {
	f.query = query
	return f.result, f.err
}

type fakeRegistrar struct {
	err     error
	called  bool
	command registerdeclared.Command
}

func (f *fakeRegistrar) Execute(_ context.Context, command registerdeclared.Command) (registerdeclared.Result, error) {
	f.called = true
	f.command = command
	if f.err != nil {
		return registerdeclared.Result{}, f.err
	}
	view := command.View()
	view.Projects[0].ID = "id-of-core"
	return registerdeclared.Result{View: view}, nil
}

func loaded(t *testing.T, architectureError string) loadgavelspace.Result {
	t.Helper()
	pattern := projecttest.TargetPattern(t, "//core/...")
	scope, err := projectvo.NewScope(pattern, nil)
	require.NoError(t, err)
	plan, err := analysisplan.NewPlan(scope, nil, nil, analysisplan.CoverageOptions{})
	require.NoError(t, err)
	project, err := declaredproject.New("core", pattern, nil, nil, plan)
	require.NoError(t, err)
	return loadgavelspace.Result{
		ConfigPath:  "/repo/.gavel/gavel.yaml",
		Declaration: gavelspacetest.Declaration(t, "my-monorepo", workspacevo.Workspace{}, project),
		View: loadgavelspace.WorkspaceView{
			TenantID:        tenant.LocalTenantID.String(),
			GavelspaceName:  "my-monorepo",
			ArchPolicyError: architectureError,
			Projects:        []loadgavelspace.ProjectView{{Name: "core"}},
		},
	}
}

func queryOf(t *testing.T, opts ...openworkspace.QueryOption) openworkspace.Query {
	t.Helper()
	query, err := openworkspace.NewQuery("/repo", opts...)
	require.NoError(t, err)
	return query
}

func TestExecute_LoadsTheDeclarationWithWhatTheQueryCarries(t *testing.T) {
	loader := &fakeLoader{result: loaded(t, "")}
	handler := openworkspace.NewHandler(loader, &fakeRegistrar{})

	_, err := handler.Execute(context.Background(), queryOf(t,
		openworkspace.WithConfigPath("/repo/ci/gavel.yaml"),
		openworkspace.WithServer("https://gavel.example", "secret"),
		openworkspace.WithProject("core"),
	))

	require.NoError(t, err)
	assert.Equal(t, "/repo", loader.query.Workspace())
	assert.Equal(t, "/repo/ci/gavel.yaml", loader.query.ConfigPath())
	assert.Equal(t, "https://gavel.example", loader.query.ServerAddress())
	assert.Equal(t, "secret", loader.query.ServerToken())
	assert.Equal(t, "core", loader.query.ProjectFilter())
}

func TestExecute_ReturnsTheWorkspaceWithItsProjectsRegistered(t *testing.T) {
	registrar := &fakeRegistrar{}
	handler := openworkspace.NewHandler(&fakeLoader{result: loaded(t, "")}, registrar)

	result, err := handler.Execute(context.Background(), queryOf(t))

	require.NoError(t, err)
	assert.True(t, registrar.called)
	require.Len(t, result.View.Projects, 1)
	assert.Equal(t, "id-of-core", result.View.Projects[0].ID)
}

func TestExecute_ABrokenArchitectureFileDoesNotStopWhoDoesNotJudge(t *testing.T) {
	handler := openworkspace.NewHandler(&fakeLoader{result: loaded(t, "rule x: unknown layer")}, &fakeRegistrar{})

	result, err := handler.Execute(context.Background(), queryOf(t))

	require.NoError(t, err)
	assert.Equal(t, "rule x: unknown layer", result.View.ArchPolicyError)
}

func TestExecute_ABrokenArchitectureFileRefusesToJudgeBeforeRegisteringAnything(t *testing.T) {
	registrar := &fakeRegistrar{}
	handler := openworkspace.NewHandler(&fakeLoader{result: loaded(t, "rule x: unknown layer")}, registrar)

	_, err := handler.Execute(context.Background(), queryOf(t, openworkspace.ToJudge()))

	require.Error(t, err)
	var unusable openworkspace.UnusableArchitectureError
	require.ErrorAs(t, err, &unusable)
	assert.Equal(t, ".gavel/architecture.yml cannot be used: rule x: unknown layer", err.Error())
	assert.False(t, registrar.called)
}

func TestExecute_AWorkspaceWithAGoodArchitectureFileIsOpenedToJudge(t *testing.T) {
	handler := openworkspace.NewHandler(&fakeLoader{result: loaded(t, "")}, &fakeRegistrar{})

	_, err := handler.Execute(context.Background(), queryOf(t, openworkspace.ToJudge()))

	require.NoError(t, err)
}

func TestExecute_ADeclarationThatCannotBeLoadedKeepsItsCauseAndNothingIsRegistered(t *testing.T) {
	cause := errors.New("load workspace: boom")
	registrar := &fakeRegistrar{}
	handler := openworkspace.NewHandler(&fakeLoader{err: cause}, registrar)

	_, err := handler.Execute(context.Background(), queryOf(t))

	require.ErrorIs(t, err, cause)
	require.ErrorContains(t, err, "open the workspace")
	assert.False(t, registrar.called)
}

func TestExecute_AProjectThatCannotBeRegisteredKeepsItsCause(t *testing.T) {
	cause := errors.New("register project core: boom")
	handler := openworkspace.NewHandler(&fakeLoader{result: loaded(t, "")}, &fakeRegistrar{err: cause})

	_, err := handler.Execute(context.Background(), queryOf(t))

	require.ErrorIs(t, err, cause)
	require.ErrorContains(t, err, "register the declared projects")
}

func TestExecute_AViewThatDoesNotMatchTheDeclarationIsRefused(t *testing.T) {
	result := loaded(t, "")
	result.View.Projects = nil
	handler := openworkspace.NewHandler(&fakeLoader{result: result}, &fakeRegistrar{})

	_, err := handler.Execute(context.Background(), queryOf(t))

	require.ErrorIs(t, err, registerdeclared.ErrInvalidCommand)
}

func TestNewQueryRefusesAWorkspaceWithoutPath(t *testing.T) {
	_, err := openworkspace.NewQuery("  ")

	require.ErrorIs(t, err, openworkspace.ErrInvalidQuery)
}

func TestNewHandlerPanicsOnNilCollaborators(t *testing.T) {
	assert.Panics(t, func() { openworkspace.NewHandler(nil, &fakeRegistrar{}) })
	assert.Panics(t, func() { openworkspace.NewHandler(&fakeLoader{}, nil) })
}
