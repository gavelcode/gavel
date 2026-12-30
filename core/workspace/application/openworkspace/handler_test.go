package openworkspace_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/projecttest"
	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
	"github.com/usegavel/gavel/core/workspace/application/openworkspace"
	"github.com/usegavel/gavel/core/workspace/application/registerdeclared"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/analysisplan"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/declaredproject"
	workspacevo "github.com/usegavel/gavel/core/workspace/domain/valueobjects/workspace"
	"github.com/usegavel/gavel/core/workspace/workspacetest"
)

type fakeLoader struct {
	result loaddeclaration.Result
	err    error
	query  loaddeclaration.Query
}

func (f *fakeLoader) Execute(_ context.Context, query loaddeclaration.Query) (loaddeclaration.Result, error) {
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

func loaded(t *testing.T, architectureError string) loaddeclaration.Result {
	t.Helper()
	pattern := projecttest.TargetPattern(t, "//core/...")
	scope, err := projectvo.NewScope(pattern, nil)
	require.NoError(t, err)
	plan, err := analysisplan.NewPlan(scope, nil, nil, analysisplan.CoverageOptions{})
	require.NoError(t, err)
	project, err := declaredproject.New("core", pattern, nil, nil, plan)
	require.NoError(t, err)
	return loaddeclaration.Result{
		ConfigPath:  "/repo/.gavel/gavel.yaml",
		Declaration: workspacetest.Declaration(t, "my-monorepo", workspacevo.Workspace{}, project),
		View: loaddeclaration.WorkspaceView{
			TenantID:        tenant.LocalTenantID.String(),
			DeclarationName: "my-monorepo",
			ArchPolicyError: architectureError,
			Projects:        []loaddeclaration.ProjectView{{Name: "core"}},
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
	require.EqualError(t, err, "load workspace: boom")
	assert.False(t, registrar.called)
}

func TestExecute_AProjectThatCannotBeRegisteredKeepsItsCause(t *testing.T) {
	cause := errors.New("register project core: boom")
	handler := openworkspace.NewHandler(&fakeLoader{result: loaded(t, "")}, &fakeRegistrar{err: cause})

	_, err := handler.Execute(context.Background(), queryOf(t))

	require.ErrorIs(t, err, cause)
	require.EqualError(t, err, "register project core: boom")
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

func TestDeclared_NamesTheProjectsOfTheDeclarationAndRegistersNone(t *testing.T) {
	loader := &fakeLoader{result: loaded(t, "")}
	registrar := &fakeRegistrar{}
	handler := openworkspace.NewHandler(loader, registrar)

	names, err := handler.Declared(context.Background(), queryOf(t, openworkspace.WithConfigPath("/repo/ci/gavel.yaml")))

	require.NoError(t, err)
	assert.Equal(t, []string{"core"}, names)
	assert.False(t, registrar.called)
	assert.Equal(t, "/repo/ci/gavel.yaml", loader.query.ConfigPath())
	assert.Empty(t, loader.query.ProjectFilter())
}

func TestDeclared_NamesTheProjectsAlsoWhenTheArchitectureCannotBeUsed(t *testing.T) {
	handler := openworkspace.NewHandler(&fakeLoader{result: loaded(t, "rule x: unknown layer")}, &fakeRegistrar{})

	names, err := handler.Declared(context.Background(), queryOf(t, openworkspace.ToJudge()))

	require.NoError(t, err)
	assert.Equal(t, []string{"core"}, names)
}

func TestDeclared_ADeclarationThatCannotBeLoadedKeepsItsCause(t *testing.T) {
	cause := errors.New("load workspace: boom")
	handler := openworkspace.NewHandler(&fakeLoader{err: cause}, &fakeRegistrar{})

	names, err := handler.Declared(context.Background(), queryOf(t))

	require.ErrorIs(t, err, cause)
	assert.Empty(t, names)
}
