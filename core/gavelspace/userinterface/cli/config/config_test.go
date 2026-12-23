package config_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
	gavelspaceagg "github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	gavelspacevo "github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/workspace"
	"github.com/usegavel/gavel/core/gavelspace/gavelspacetest"
	"github.com/usegavel/gavel/core/gavelspace/userinterface/cli/config"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	"github.com/usegavel/gavel/core/project/projecttest"
)

var testUUID = uuid.MustParse("11111111-1111-1111-1111-111111111111")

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
	gs, err := gavelspaceagg.NewGavelspace(tenant.LocalTenantID, gavelspacetest.ID(t, name))
	require.NoError(t, err)
	return gs
}

func newProject(t *testing.T, name, pattern string) projectagg.Project {
	t.Helper()
	p, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, name+"-key"), projecttest.Name(t, name), projecttest.TargetPattern(t, pattern), projecttest.Moment)
	require.NoError(t, err)
	return p
}

func newProjectWithGate(t *testing.T, name, pattern string) projectagg.Project {
	t.Helper()
	rule, err := gatepolicy.NewRule("code_quality", gatepolicy.StrategyCountBySeverity,
		gatepolicy.WithThreshold(gatepolicy.ThresholdMaxError, 0),
		gatepolicy.WithThreshold(gatepolicy.ThresholdMaxWarning, 0),
		gatepolicy.WithThreshold(gatepolicy.ThresholdMaxNote, 0))
	require.NoError(t, err)
	gate, err := gatepolicy.NewPolicy([]gatepolicy.Rule{rule})
	require.NoError(t, err)
	project, err := projectagg.ReconstituteProject(
		projectvo.NewProjectID(testUUID),
		tenant.LocalTenantID,
		name+"-key", name, "main",
		projecttest.TargetPattern(t, pattern), nil, gate, 1,
	)
	require.NoError(t, err)
	return project
}

func TestConfigOutputsJSON(t *testing.T) {
	gs := newGavelspace(t, "myrepo")
	proj := newProjectWithGate(t, "core", "//core/...")
	finder := fakeFinder{declaration: loadgavelspace.Declaration{Gavelspace: gs, Projects: []projectagg.Project{proj}}}
	handler := loadgavelspace.NewHandler(finder)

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
	handler := loadgavelspace.NewHandler(fakeFinder{})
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
	handler := loadgavelspace.NewHandler(finder)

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
	finder := fakeFinder{declaration: loadgavelspace.Declaration{Gavelspace: gs}}
	handler := loadgavelspace.NewHandler(finder)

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
	finder := fakeFinder{declaration: loadgavelspace.Declaration{Gavelspace: gs}}
	handler := loadgavelspace.NewHandler(finder)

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
	handler := loadgavelspace.NewHandler(finder)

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
	handler := loadgavelspace.NewHandler(finder)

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
	declared, err := workspace.New(gavelspacevo.NewServerConfig("https://gavel.example.com", "tok"), nil, nil)
	require.NoError(t, err)

	finder := fakeFinder{declaration: loadgavelspace.Declaration{Gavelspace: gs, Projects: []projectagg.Project{newProject(t, "core", "//core/...")}, Workspace: declared}}
	handler := loadgavelspace.NewHandler(finder)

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
