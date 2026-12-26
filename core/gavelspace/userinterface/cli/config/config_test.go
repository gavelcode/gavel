package config_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
	gavelspaceagg "github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	gavelspacevo "github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/analysisplan"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaredproject"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/workspace"
	"github.com/usegavel/gavel/core/gavelspace/gavelspacetest"
	"github.com/usegavel/gavel/core/gavelspace/userinterface/cli/config"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/projecttest"
)

type fakeFinder struct {
	declaration loadgavelspace.Declaration
	err         error
}

func (f fakeFinder) LoadFromConfig(_ string) (loadgavelspace.Declaration, error) {
	return f.declaration, f.err
}

func workspaceOK() (string, error)   { return "/tmp/ws", nil }
func workspaceFail() (string, error) { return "", errors.New("no workspace") }

func newGavelspace(t *testing.T, name string) gavelspaceagg.Gavelspace {
	t.Helper()
	gs, err := gavelspaceagg.NewGavelspace(tenant.LocalTenantID, gavelspacetest.ID(t, name), gavelspacetest.Moment)
	require.NoError(t, err)
	return gs
}

type fakeRules struct {
	gate map[string][]loadgavelspace.GateRuleView
}

func (f fakeRules) Preview(_ tenant.TenantID, declared declaredproject.Project) (loadgavelspace.ProjectDraft, error) {
	return loadgavelspace.ProjectDraft{Key: declared.Key(), DefaultBranch: "main", GateRules: f.gate[declared.Name()]}, nil
}

func newProject(t *testing.T, name, pattern string) declaredproject.Project {
	t.Helper()
	scope, err := projectvo.NewScope(projecttest.TargetPattern(t, pattern), nil)
	require.NoError(t, err)
	plan, err := analysisplan.NewPlan(scope, nil, nil, analysisplan.CoverageOptions{})
	require.NoError(t, err)
	project, err := declaredproject.New(name, projecttest.TargetPattern(t, pattern), nil, nil, plan)
	require.NoError(t, err)
	return project
}

var codeQualityGate = map[string][]loadgavelspace.GateRuleView{
	"core": {{Subtype: "code_quality", Strategy: "count_by_severity"}},
}

func TestConfigOutputsJSON(t *testing.T) {
	gs := newGavelspace(t, "myrepo")
	proj := newProject(t, "core", "//core/...")
	finder := fakeFinder{declaration: loadgavelspace.Declaration{TenantID: gs.TenantID(), Name: gs.ID(), Projects: gavelspacetest.Projects(t, proj)}}
	handler := loadgavelspace.NewHandler(finder, fakeRules{gate: codeQualityGate})

	cmd := config.NewCommand(workspaceOK, handler)
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"--config", "/tmp/gavel.yaml"})

	err := cmd.Execute()

	require.NoError(t, err)
	var out map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &out))
	assert.Equal(t, "/tmp/gavel.yaml", out["config_path"])
	assert.Equal(t, "myrepo", out["gavelspace"])
	projects := out["projects"].([]any)
	require.Len(t, projects, 1)
	p := projects[0].(map[string]any)
	assert.Equal(t, "core", p["name"])
	assert.Equal(t, "//core/...", p["pattern"])
	gate := p["quality_gate"].(map[string]any)
	rules := gate["rules"].([]any)
	require.Len(t, rules, 1)
	assert.Equal(t, "code_quality", rules[0].(map[string]any)["subtype"])
}

func TestConfigWorkspaceResolverError(t *testing.T) {
	handler := loadgavelspace.NewHandler(fakeFinder{}, fakeRules{})
	cmd := config.NewCommand(workspaceFail, handler)
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{})

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "no workspace")
}

func TestConfigHandlerError(t *testing.T) {
	finder := fakeFinder{err: errors.New("bad config")}
	handler := loadgavelspace.NewHandler(finder, fakeRules{})

	cmd := config.NewCommand(workspaceOK, handler)
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"--config", "/tmp/gavel.yaml"})

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "load config")
}

func TestConfigResolvesConfigPathFromGavelDir(t *testing.T) {
	dir := t.TempDir()
	gavelDir := filepath.Join(dir, ".gavel")
	require.NoError(t, os.MkdirAll(gavelDir, 0o755))
	configFile := filepath.Join(gavelDir, "gavel.yaml")
	require.NoError(t, os.WriteFile(configFile, []byte("name: test"), 0o644))

	gs := newGavelspace(t, "test")
	finder := fakeFinder{declaration: loadgavelspace.Declaration{TenantID: gs.TenantID(), Name: gs.ID()}}
	handler := loadgavelspace.NewHandler(finder, fakeRules{})

	resolver := func() (string, error) { return dir, nil }
	cmd := config.NewCommand(resolver, handler)
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{})

	err := cmd.Execute()

	require.NoError(t, err)
	var out map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &out))
	assert.Equal(t, configFile, out["config_path"])
}

func TestConfigResolvesConfigPathFromRoot(t *testing.T) {
	dir := t.TempDir()
	configFile := filepath.Join(dir, "gavel.yaml")
	require.NoError(t, os.WriteFile(configFile, []byte("name: test"), 0o644))

	gs := newGavelspace(t, "test")
	finder := fakeFinder{declaration: loadgavelspace.Declaration{TenantID: gs.TenantID(), Name: gs.ID()}}
	handler := loadgavelspace.NewHandler(finder, fakeRules{})

	resolver := func() (string, error) { return dir, nil }
	cmd := config.NewCommand(resolver, handler)
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{})

	err := cmd.Execute()

	require.NoError(t, err)
	var out map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &out))
	assert.Equal(t, configFile, out["config_path"])
}

func TestConfigFallsBackToGavelDirPath(t *testing.T) {
	dir := t.TempDir()

	finder := fakeFinder{err: errors.New("not found")}
	handler := loadgavelspace.NewHandler(finder, fakeRules{})

	resolver := func() (string, error) { return dir, nil }
	cmd := config.NewCommand(resolver, handler)
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{})

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "load config")
}

func TestConfigOmitsEmptyGavelspaceAndServer(t *testing.T) {
	finder := fakeFinder{}
	handler := loadgavelspace.NewHandler(finder, fakeRules{})

	cmd := config.NewCommand(workspaceOK, handler)
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"--config", "/tmp/gavel.yaml"})

	err := cmd.Execute()

	require.NoError(t, err)
	var out map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &out))
	_, hasGavelspace := out["gavelspace"]
	_, hasServer := out["server"]
	assert.False(t, hasGavelspace)
	assert.False(t, hasServer)
}

func TestConfigIncludesServerURL(t *testing.T) {
	gs := newGavelspace(t, "myrepo")
	declared, err := workspace.New(gavelspacevo.NewServerConfig("https://gavel.example.com", "tok"), nil)
	require.NoError(t, err)

	finder := fakeFinder{declaration: loadgavelspace.Declaration{TenantID: gs.TenantID(), Name: gs.ID(), Projects: gavelspacetest.Projects(t, newProject(t, "core", "//core/...")), Workspace: declared}}
	handler := loadgavelspace.NewHandler(finder, fakeRules{})

	cmd := config.NewCommand(workspaceOK, handler)
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"--config", "/tmp/gavel.yaml"})

	err = cmd.Execute()

	require.NoError(t, err)
	var out map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &out))
	assert.Equal(t, "https://gavel.example.com", out["server"])
}

func TestRegisterFlagsBindsConfigFlag(t *testing.T) {
	cmd := &cobra.Command{}
	opts := &config.Options{}

	config.RegisterFlags(cmd, opts)

	assert.NotNil(t, cmd.Flags().Lookup("config"))
}
