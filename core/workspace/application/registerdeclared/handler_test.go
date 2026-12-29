package registerdeclared_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/projecttest"
	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
	"github.com/usegavel/gavel/core/workspace/application/registerdeclared"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/analysisplan"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/declaredproject"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/workspace"
	"github.com/usegavel/gavel/core/workspace/workspacetest"
)

const testTenant = "22222222-2222-2222-2222-222222222222"

type registration struct {
	tenantID string
	name     string
}

type fakeRegistry struct {
	registered []registration
	failOn     string
	err        error
}

func (f *fakeRegistry) Register(_ context.Context, tenantID tenant.TenantID, declared declaredproject.Project) (registerdeclared.Registered, error) {
	if declared.Name() == f.failOn {
		return registerdeclared.Registered{}, f.err
	}
	f.registered = append(f.registered, registration{tenantID: tenantID.String(), name: declared.Name()})
	return registerdeclared.Registered{ID: fmt.Sprintf("id-of-%s", declared.Name()), Key: "key-of-" + declared.Name()}, nil
}

func declared(t *testing.T, name, pattern string) declaredproject.Project {
	t.Helper()
	scope, err := projectvo.NewScope(projecttest.TargetPattern(t, pattern), nil)
	require.NoError(t, err)
	plan, err := analysisplan.NewPlan(scope, nil, nil, analysisplan.CoverageOptions{})
	require.NoError(t, err)
	project, err := declaredproject.New(name, projecttest.TargetPattern(t, pattern), nil, nil, plan)
	require.NoError(t, err)
	return project
}

func loaded(t *testing.T, names ...string) loaddeclaration.Result {
	t.Helper()
	result := loaddeclaration.Result{View: loaddeclaration.WorkspaceView{TenantID: testTenant, DeclarationName: "repo"}}
	projects := make([]declaredproject.Project, 0, len(names))
	for _, name := range names {
		projects = append(projects, declared(t, name, "//"+name+"/..."))
		result.View.Projects = append(result.View.Projects, loaddeclaration.ProjectView{Name: name, Key: name, TargetPattern: "//" + name + "/..."})
	}
	result.Declaration = workspacetest.Declaration(t, "repo", workspace.Workspace{}, projects...)
	return result
}

func TestExecuteRegistersEveryDeclaredProjectInOrder(t *testing.T) {
	registry := &fakeRegistry{}
	cmd, err := registerdeclared.NewCommand(loaded(t, "core", "web"))
	require.NoError(t, err)

	_, err = registerdeclared.NewHandler(registry).Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, []registration{{tenantID: testTenant, name: "core"}, {tenantID: testTenant, name: "web"}}, registry.registered)
}

func TestExecuteGivesTheViewTheIdentityTheProjectsWereBornWith(t *testing.T) {
	cmd, err := registerdeclared.NewCommand(loaded(t, "core", "web"))
	require.NoError(t, err)

	result, err := registerdeclared.NewHandler(&fakeRegistry{}).Execute(context.Background(), cmd)

	require.NoError(t, err)
	require.Len(t, result.View.Projects, 2)
	assert.Equal(t, "id-of-core", result.View.Projects[0].ID)
	assert.Equal(t, "key-of-core", result.View.Projects[0].Key)
	assert.Equal(t, "id-of-web", result.View.Projects[1].ID)
	assert.Equal(t, "core", result.View.Projects[0].Name)
	assert.Equal(t, "//web/...", result.View.Projects[1].TargetPattern)
	assert.Equal(t, "repo", result.View.DeclarationName)
}

func TestExecuteLeavesTheLoadedViewAsItWas(t *testing.T) {
	source := loaded(t, "core")
	cmd, err := registerdeclared.NewCommand(source)
	require.NoError(t, err)

	_, err = registerdeclared.NewHandler(&fakeRegistry{}).Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Empty(t, source.View.Projects[0].ID)
}

func TestExecuteSaysWhichProjectCouldNotBeRegistered(t *testing.T) {
	boom := errors.New("duplicate project key: web")
	registry := &fakeRegistry{failOn: "web", err: boom}
	cmd, err := registerdeclared.NewCommand(loaded(t, "core", "web", "api"))
	require.NoError(t, err)

	_, err = registerdeclared.NewHandler(registry).Execute(context.Background(), cmd)

	require.Error(t, err)
	require.ErrorIs(t, err, boom)
	assert.Contains(t, err.Error(), "register project web")
	assert.Len(t, registry.registered, 1, "nothing after the refused project is attempted")
}

func TestNewCommandRefusesWhatDoesNotAddUp(t *testing.T) {
	tests := []struct {
		name   string
		loaded func() loaddeclaration.Result
	}{
		{name: "no tenant", loaded: func() loaddeclaration.Result {
			result := loaded(t, "core")
			result.View.TenantID = " "
			return result
		}},
		{name: "a tenant that is not an id", loaded: func() loaddeclaration.Result {
			result := loaded(t, "core")
			result.View.TenantID = "not-a-uuid"
			return result
		}},
		{name: "fewer declared projects than in the view", loaded: func() loaddeclaration.Result {
			result := loaded(t, "core", "web")
			result.Declaration = workspacetest.Declaration(t, "repo", workspace.Workspace{}, declared(t, "core", "//core/..."))
			return result
		}},
		{name: "names that differ", loaded: func() loaddeclaration.Result {
			result := loaded(t, "core")
			result.View.Projects[0].Name = "other"
			return result
		}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := registerdeclared.NewCommand(testCase.loaded())

			require.Error(t, err)
			require.ErrorIs(t, err, registerdeclared.ErrInvalidCommand)
			assert.Equal(t, failure.Validation, failure.Of(err))
		})
	}
}

func TestNewHandlerPanicsOnNilRegistry(t *testing.T) {
	assert.Panics(t, func() { registerdeclared.NewHandler(nil) })
}

func TestNewCommandNamesTheTenantWhenItIsNotAnId(t *testing.T) {
	result := loaded(t, "core")
	result.View.TenantID = "not-a-uuid"

	_, err := registerdeclared.NewCommand(result)

	require.ErrorIs(t, err, registerdeclared.ErrInvalidCommand)
	assert.ErrorContains(t, err, "tenant id")
}
