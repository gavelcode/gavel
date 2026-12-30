package gavelspaceworkspace_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/declaredworkspace"
	"github.com/usegavel/gavel/core/casefile/infrastructure/gavelspaceworkspace"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/create"
	projectmemory "github.com/usegavel/gavel/core/project/infrastructure/memory"
	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
	"github.com/usegavel/gavel/core/workspace/application/openworkspace"
	"github.com/usegavel/gavel/core/workspace/application/registerdeclared"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/declaredproject"
	"github.com/usegavel/gavel/core/workspace/infrastructure/archconfig"
	"github.com/usegavel/gavel/core/workspace/infrastructure/gavelconfig"
	"github.com/usegavel/gavel/core/workspace/infrastructure/installer"
	"github.com/usegavel/gavel/core/workspace/infrastructure/projectregistry"
)

var _ declaredworkspace.Registrar = (*gavelspaceworkspace.Registrar)(nil)

const twoProjects = `
name: my-monorepo
server:
  url: https://gavel.example
  token: secret
bazel_config: [ci]
projects:
  - name: backend
    pattern: //backend/...
    exclude: [//backend/gen/...]
    tooling:
      go: [golangci-lint]
    quality_gate:
      findings:
        max_error: 1
  - name: web
    pattern: //web/...
`

func writeConfig(t *testing.T, data string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "gavel.yaml")
	require.NoError(t, os.WriteFile(path, []byte(data), 0o600))
	return path
}

func registrar(registry registerdeclared.ProjectRegistry, rules loaddeclaration.ProjectRules) *gavelspaceworkspace.Registrar {
	return gavelspaceworkspace.New(openworkspace.NewHandler(
		loaddeclaration.NewHandler(gavelconfig.NewWorkspaceFinder(), rules, installer.NewInstaller()),
		registerdeclared.NewHandler(registry),
	))
}

func realRegistrar() *gavelspaceworkspace.Registrar {
	registry := projectregistry.New(create.NewHandler(projectmemory.NewProjectRepository()))
	return registrar(registry, registry)
}

func TestNewPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { gavelspaceworkspace.New(nil) })
}

func TestRegisterDescribesTheWorkspaceWithTheProjectsRegistered(t *testing.T) {
	declared, err := realRegistrar().Register(context.Background(), declaredworkspace.Request{Workspace: t.TempDir(), ConfigPath: writeConfig(t, twoProjects)})

	require.NoError(t, err)
	assert.Equal(t, "my-monorepo", declared.Gavelspace)
	assert.Equal(t, "https://gavel.example", declared.ServerURL)
	assert.Equal(t, "secret", declared.ServerToken)
	assert.NotEmpty(t, declared.TenantID)
	require.Len(t, declared.Projects, 2)
	backend := declared.Projects[0]
	assert.NotEmpty(t, backend.ID)
	assert.Equal(t, "backend", backend.Key)
	assert.Equal(t, "backend", backend.Name)
	assert.Equal(t, "//backend/...", backend.TargetPattern)
	assert.Equal(t, []string{"//backend/gen/..."}, backend.ExcludePatterns)
	assert.Equal(t, "main", backend.DefaultBranch)
	assert.Equal(t, []string{"go"}, backend.Languages)
	assert.Equal(t, map[string][]string{"go": {"golangci-lint"}}, backend.ToolSelection)
	assert.Equal(t, []string{"ci"}, backend.BazelConfigs)
	require.NotEmpty(t, backend.GateRules)
	assert.Equal(t, "code_quality", backend.GateRules[0].Subtype)
	assert.Equal(t, "web", declared.Projects[1].Name)
}

func TestRegisterKeepsOnlyTheProjectAsked(t *testing.T) {
	declared, err := realRegistrar().Register(context.Background(), declaredworkspace.Request{Workspace: t.TempDir(), ConfigPath: writeConfig(t, twoProjects), Project: "web"})

	require.NoError(t, err)
	require.Len(t, declared.Projects, 1)
	assert.Equal(t, "web", declared.Projects[0].Name)
}

type refusingRegistry struct{ err error }

func (r refusingRegistry) Register(context.Context, tenant.TenantID, declaredproject.Project) (registerdeclared.Registered, error) {
	return registerdeclared.Registered{}, r.err
}

func TestRegisterReportsAProjectTheRegistryRefuses(t *testing.T) {
	registry := projectregistry.New(create.NewHandler(projectmemory.NewProjectRepository()))
	refusal := errors.New("duplicate project key: backend")

	_, err := registrar(refusingRegistry{err: refusal}, registry).Register(context.Background(), declaredworkspace.Request{Workspace: t.TempDir(), ConfigPath: writeConfig(t, twoProjects)})

	require.ErrorIs(t, err, refusal)
}

func TestRegisterReportsAConfigThatCannotBeRead(t *testing.T) {
	_, err := realRegistrar().Register(context.Background(), declaredworkspace.Request{Workspace: t.TempDir(), ConfigPath: filepath.Join(t.TempDir(), "missing.yaml")})

	require.Error(t, err)
}

func TestRegisterSaysAFileThatCannotBeLoadedInTheWordsOfTheFile(t *testing.T) {
	config := writeConfig(t, "name: m\nprojects:\n  - name: web\n    pattern: not-a-pattern\n")

	_, err := realRegistrar().Register(context.Background(), declaredworkspace.Request{Workspace: t.TempDir(), ConfigPath: config})

	require.Error(t, err)
	assert.Equal(t, `load workspace: parse gavel config: projects[0] "web": pattern: invalid project: target_pattern must be a valid Bazel pattern (e.g. //pkg/...)`, err.Error())
}

func TestRegisterSaysAProjectThatCannotBeRegisteredInTheWordsOfTheRegistry(t *testing.T) {
	registry := projectregistry.New(create.NewHandler(projectmemory.NewProjectRepository()))
	config := writeConfig(t, "name: m\nprojects:\n  - name: backend\n    pattern: //backend/...\n")

	_, err := registrar(refusingRegistry{err: errors.New("duplicate project key: backend")}, registry).Register(context.Background(), declaredworkspace.Request{Workspace: t.TempDir(), ConfigPath: config})

	require.Error(t, err)
	assert.Equal(t, "register project backend: duplicate project key: backend", err.Error())
}

func writeArchitecture(t *testing.T, content string) string {
	t.Helper()
	workspace := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, ".gavel"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(workspace, ".gavel", "architecture.yml"), []byte(content), 0o600))
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, "d"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(workspace, "d", "file.go"), []byte("package d\n"), 0o600))
	return workspace
}

func registrarReadingArchitecture() *gavelspaceworkspace.Registrar {
	registry := projectregistry.New(create.NewHandler(projectmemory.NewProjectRepository()))
	return gavelspaceworkspace.New(openworkspace.NewHandler(
		loaddeclaration.NewHandler(gavelconfig.NewWorkspaceFinder(), registry, installer.NewInstaller(), loaddeclaration.WithArchPolicyLoader(archconfig.NewPolicyLoader())),
		registerdeclared.NewHandler(registry),
	))
}

func TestRegisterRefusesAWorkspaceWhoseArchitectureCannotBeUsed(t *testing.T) {
	workspace := writeArchitecture(t, "layers:\n  domain: [\"d/...\"]\ndeny_rules: []\n")

	_, err := registrarReadingArchitecture().Register(context.Background(), declaredworkspace.Request{Workspace: workspace, ConfigPath: writeConfig(t, twoProjects)})

	require.Error(t, err)
	assert.Contains(t, err.Error(), ".gavel/architecture.yml cannot be used")
	assert.Contains(t, err.Error(), "deny_rules")
}

func TestRegisterSaysWhetherTheArchitectureLooksForCircles(t *testing.T) {
	withCircles := writeArchitecture(t, "layers:\n  domain: [\"d/...\"]\ndetect_cycles: true\n")
	without := writeArchitecture(t, "layers:\n  domain: [\"d/...\"]\n")

	looking, err := registrarReadingArchitecture().Register(context.Background(), declaredworkspace.Request{Workspace: withCircles, ConfigPath: writeConfig(t, twoProjects)})
	require.NoError(t, err)
	notLooking, err := registrarReadingArchitecture().Register(context.Background(), declaredworkspace.Request{Workspace: without, ConfigPath: writeConfig(t, twoProjects)})
	require.NoError(t, err)

	assert.True(t, looking.Projects[0].DetectsCycles)
	assert.False(t, notLooking.Projects[0].DetectsCycles)
}

func TestRegisterRefusesAWorkspaceWhoseLayerMatchesNoFolder(t *testing.T) {
	workspace := writeArchitecture(t, "layers:\n  domain: [\"d/...\"]\n  application: [\"internal/aplication/...\"]\n")

	_, err := registrarReadingArchitecture().Register(context.Background(), declaredworkspace.Request{Workspace: workspace, ConfigPath: writeConfig(t, twoProjects)})

	require.Error(t, err)
	assert.Contains(t, err.Error(), ".gavel/architecture.yml cannot be used")
	assert.Contains(t, err.Error(), "application (internal/aplication/...)")
}

func TestRegisterAnswersWithTheServerAndTheTokenOfTheFileWhenNothingIsGiven(t *testing.T) {
	declared, err := realRegistrar().Register(context.Background(), declaredworkspace.Request{Workspace: t.TempDir(), ConfigPath: writeConfig(t, twoProjects)})

	require.NoError(t, err)
	assert.Equal(t, "https://gavel.example", declared.ServerURL)
	assert.Equal(t, "secret", declared.ServerToken)
}

func TestRegisterAnswersWithTheTokenGivenForTheServerOfTheFile(t *testing.T) {
	declared, err := realRegistrar().Register(context.Background(), declaredworkspace.Request{Workspace: t.TempDir(), ConfigPath: writeConfig(t, twoProjects), ServerToken: "hand"})

	require.NoError(t, err)
	assert.Equal(t, "https://gavel.example", declared.ServerURL)
	assert.Equal(t, "hand", declared.ServerToken)
}

func TestRegisterNeverSendsTheTokenOfTheFileToAnotherServer(t *testing.T) {
	declared, err := realRegistrar().Register(context.Background(), declaredworkspace.Request{Workspace: t.TempDir(), ConfigPath: writeConfig(t, twoProjects), ServerAddress: "https://other.example"})

	require.NoError(t, err)
	assert.Equal(t, "https://other.example", declared.ServerURL)
	assert.Empty(t, declared.ServerToken)
}

func TestRegisterRefusesAServerGivenThatIsNotAnAddressInItsOwnWords(t *testing.T) {
	_, err := realRegistrar().Register(context.Background(), declaredworkspace.Request{Workspace: t.TempDir(), ConfigPath: writeConfig(t, twoProjects), ServerAddress: "localhost:8080", ServerToken: "hand"})

	require.Error(t, err)
	assert.EqualError(t, err, `load workspace: --server: invalid server: the address "localhost:8080" must start with http:// or https://`)
}

func TestRegisterSaysAProjectNotDeclaredWithoutTheNamesOfTheQuery(t *testing.T) {
	config := writeConfig(t, "name: m\nprojects:\n  - name: backend\n    pattern: //backend/...\n")

	_, err := realRegistrar().Register(context.Background(), declaredworkspace.Request{Workspace: t.TempDir(), ConfigPath: config, Project: "nope"})

	require.Error(t, err)
	assert.Equal(t, `project "nope" is not declared; the declared projects are: backend`, err.Error())
}

func TestDeclaredNamesTheProjectsOfTheFileWithoutRegisteringThem(t *testing.T) {
	registrar := realRegistrar()
	request := declaredworkspace.Request{Workspace: t.TempDir(), ConfigPath: writeConfig(t, twoProjects)}

	names, err := registrar.Declared(context.Background(), request)
	require.NoError(t, err)
	registered, registerErr := registrar.Register(context.Background(), request)

	assert.Equal(t, []string{"backend", "web"}, names)
	require.NoError(t, registerErr, "naming the projects leaves them free to be registered")
	assert.Len(t, registered.Projects, 2)
}

func TestDeclaredNamesTheProjectsAlsoWhenTheArchitectureCannotBeUsed(t *testing.T) {
	workspace := writeArchitecture(t, "layers:\n  domain: [\"d/...\"]\ndeny_rules: []\n")

	names, err := registrarReadingArchitecture().Declared(context.Background(), declaredworkspace.Request{Workspace: workspace, ConfigPath: writeConfig(t, twoProjects)})

	require.NoError(t, err)
	assert.Equal(t, []string{"backend", "web"}, names)
}

func TestDeclaredReportsAConfigThatCannotBeRead(t *testing.T) {
	names, err := realRegistrar().Declared(context.Background(), declaredworkspace.Request{Workspace: t.TempDir(), ConfigPath: filepath.Join(t.TempDir(), "missing.yaml")})

	require.Error(t, err)
	assert.Empty(t, names)
}
