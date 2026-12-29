package config_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	gavelspaceagg "github.com/usegavel/gavel/core/project/domain/aggregates/gavelspace"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/projecttest"
	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/analysisplan"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/archpolicy"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/declaredproject"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/workspace"
	"github.com/usegavel/gavel/core/workspace/userinterface/cli/config"
	"github.com/usegavel/gavel/core/workspace/workspacetest"
)

type fakeFinder struct {
	declaration loaddeclaration.Found
	err         error
}

func (f fakeFinder) Load(_, explicit string) (loaddeclaration.Found, error) {
	declaration := f.declaration
	if explicit != "" {
		declaration.ConfigPath = explicit
	}
	return declaration, f.err
}

func workspaceOK() (string, error)   { return "/tmp/ws", nil }
func workspaceFail() (string, error) { return "", errors.New("no workspace") }

func newGavelspace(t *testing.T, name string) gavelspaceagg.Gavelspace {
	t.Helper()
	gs, err := gavelspaceagg.NewGavelspace(tenant.LocalTenantID, projecttest.GavelspaceID(t, name), projecttest.Moment)
	require.NoError(t, err)
	return gs
}

type fakeRules struct {
	gate map[string][]loaddeclaration.GateRuleView
}

func (f fakeRules) Preview(_ tenant.TenantID, declared declaredproject.Project) (loaddeclaration.ProjectDraft, error) {
	return loaddeclaration.ProjectDraft{Key: declared.Key(), DefaultBranch: "main", GateRules: f.gate[declared.Name()]}, nil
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

var codeQualityGate = map[string][]loaddeclaration.GateRuleView{
	"core": {{Subtype: "code_quality", Strategy: "count_by_severity"}},
}

func TestConfigOutputsJSON(t *testing.T) {
	gs := newGavelspace(t, "myrepo")
	proj := newProject(t, "core", "//core/...")
	finder := fakeFinder{declaration: loaddeclaration.Found{TenantID: gs.TenantID(), Declaration: workspacetest.Declaration(t, gs.ID().String(), workspace.Workspace{}, proj)}}
	handler := loaddeclaration.NewHandler(finder, fakeRules{gate: codeQualityGate}, workspacetest.Tools{})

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
	handler := loaddeclaration.NewHandler(fakeFinder{}, fakeRules{}, workspacetest.Tools{})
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
	handler := loaddeclaration.NewHandler(finder, fakeRules{}, workspacetest.Tools{})

	cmd := config.NewCommand(workspaceOK, handler)
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"--config", "/tmp/gavel.yaml"})

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "load config")
}

func TestConfigShowsTheFileTheFinderReadWhenNoPathWasGiven(t *testing.T) {
	gs := newGavelspace(t, "test")
	finder := fakeFinder{declaration: loaddeclaration.Found{ConfigPath: "/ws/.gavel/gavel.yaml", TenantID: gs.TenantID(), Declaration: workspacetest.Declaration(t, gs.ID().String(), workspace.Workspace{}, newProject(t, "core", "//core/..."))}}
	handler := loaddeclaration.NewHandler(finder, fakeRules{}, workspacetest.Tools{})
	cmd := config.NewCommand(workspaceOK, handler)
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{})

	require.NoError(t, cmd.Execute())

	var out map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &out))
	assert.Equal(t, "/ws/.gavel/gavel.yaml", out["config_path"])
}

func TestConfigFallsBackToGavelDirPath(t *testing.T) {
	dir := t.TempDir()

	finder := fakeFinder{err: errors.New("not found")}
	handler := loaddeclaration.NewHandler(finder, fakeRules{}, workspacetest.Tools{})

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
	handler := loaddeclaration.NewHandler(finder, fakeRules{}, workspacetest.Tools{})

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
	declared, err := workspace.New(workspacetest.Server(t, "https://gavel.example.com", "tok"), nil)
	require.NoError(t, err)

	finder := fakeFinder{declaration: loaddeclaration.Found{TenantID: gs.TenantID(), Declaration: workspacetest.Declaration(t, gs.ID().String(), declared, newProject(t, "core", "//core/..."))}}
	handler := loaddeclaration.NewHandler(finder, fakeRules{}, workspacetest.Tools{})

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

type failingArchLoader struct{ err error }

func (l failingArchLoader) LoadPolicy(string) (archpolicy.Policy, error) {
	return archpolicy.Policy{}, l.err
}

func TestConfigTellsAnArchitecturePolicyThatCannotBeRead(t *testing.T) {
	gs := newGavelspace(t, "myrepo")
	finder := fakeFinder{declaration: loaddeclaration.Found{TenantID: gs.TenantID(), Declaration: workspacetest.Declaration(t, gs.ID().String(), workspace.Workspace{}, newProject(t, "core", "//core/..."))}}
	handler := loaddeclaration.NewHandler(finder, fakeRules{}, workspacetest.Tools{}, loaddeclaration.WithArchPolicyLoader(failingArchLoader{err: errors.New("field deny_rules not found")}))
	cmd := config.NewCommand(workspaceOK, handler)
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{})

	require.NoError(t, cmd.Execute())

	var out map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &out))
	assert.Contains(t, out["architecture_error"], "deny_rules")
	assert.Equal(t, []any{"core"}, out["unjudgeable_projects"])
	assert.Equal(t, "gavel judge does not run for any project until it is fixed", out["architecture_stops"])
}

func TestConfigTellsWhatEachRuleOfTheGateAsksFor(t *testing.T) {
	space := newGavelspace(t, "myrepo")
	proj := newProject(t, "core", "//core/...")
	resolved := 3
	delta := -0.5
	gate := map[string][]loaddeclaration.GateRuleView{"core": {
		{Subtype: "code_quality", Strategy: "count_by_severity", Thresholds: map[string]float64{"maxError": 0, "maxWarning": 10}, MinResolved: &resolved},
		{Subtype: "coverage", Strategy: "min_percentage", Thresholds: map[string]float64{"min": 80.5}, MinDelta: &delta},
		{Subtype: "license", Strategy: "forbidden_list", Forbidden: []string{"GPL-3.0", "AGPL-3.0"}},
		{Subtype: "violations", Strategy: "max_violations"},
	}}
	finder := fakeFinder{declaration: loaddeclaration.Found{TenantID: space.TenantID(), Declaration: workspacetest.Declaration(t, space.ID().String(), workspace.Workspace{}, proj)}}
	cmd := config.NewCommand(workspaceOK, loaddeclaration.NewHandler(finder, fakeRules{gate: gate}, workspacetest.Tools{}))
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{})

	require.NoError(t, cmd.Execute())

	var out map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &out))
	rules := out["projects"].([]any)[0].(map[string]any)["quality_gate"].(map[string]any)["rules"].([]any)
	require.Len(t, rules, 4)
	quality := rules[0].(map[string]any)
	assert.Equal(t, map[string]any{"max_error": float64(0), "max_warning": float64(10)}, quality["thresholds"])
	assert.Equal(t, float64(3), quality["min_resolved"])
	assert.NotContains(t, quality, "forbidden")
	assert.NotContains(t, quality, "min_delta")
	coverage := rules[1].(map[string]any)
	assert.Equal(t, map[string]any{"min": 80.5}, coverage["thresholds"])
	assert.Equal(t, -0.5, coverage["min_delta"])
	license := rules[2].(map[string]any)
	assert.Equal(t, []any{"GPL-3.0", "AGPL-3.0"}, license["forbidden"])
	assert.NotContains(t, license, "thresholds")
	bare := rules[3].(map[string]any)
	assert.Equal(t, map[string]any{"subtype": "violations", "strategy": "max_violations"}, bare)
	assert.Equal(t, "count_by_severity", quality["strategy"])
	assert.Equal(t, "forbidden_list", license["strategy"])
}

func TestConfigSaysThatARuleWithoutLimitsAllowsNoFinding(t *testing.T) {
	space := newGavelspace(t, "myrepo")
	gate := map[string][]loaddeclaration.GateRuleView{"core": {{Subtype: "code_quality", Strategy: "zero_tolerance"}}}
	finder := fakeFinder{declaration: loaddeclaration.Found{TenantID: space.TenantID(), Declaration: workspacetest.Declaration(t, space.ID().String(), workspace.Workspace{}, newProject(t, "core", "//core/..."))}}
	cmd := config.NewCommand(workspaceOK, loaddeclaration.NewHandler(finder, fakeRules{gate: gate}, workspacetest.Tools{}))
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{})

	require.NoError(t, cmd.Execute())

	var out map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &out))
	rules := out["projects"].([]any)[0].(map[string]any)["quality_gate"].(map[string]any)["rules"].([]any)
	assert.Equal(t, "zero_tolerance", rules[0].(map[string]any)["strategy"])
}

func TestRegisterFlagsGivesTheCommandItsConfigFlagFromTheGeneratedOptions(t *testing.T) {
	cmd := config.NewCommand(workspaceOK, loaddeclaration.NewHandler(fakeFinder{}, fakeRules{}, workspacetest.Tools{}))

	flag := cmd.Flags().Lookup("config")

	require.NotNil(t, flag)
	assert.Equal(t, "Path to gavel.yaml.", flag.Usage)
}

func configOutputWith(t *testing.T, declared workspace.Workspace, args ...string) (map[string]any, string) {
	t.Helper()
	gs := newGavelspace(t, "myrepo")
	finder := fakeFinder{declaration: loaddeclaration.Found{TenantID: gs.TenantID(), Declaration: workspacetest.Declaration(t, gs.ID().String(), declared, newProject(t, "core", "//core/..."))}}
	cmd := config.NewCommand(workspaceOK, loaddeclaration.NewHandler(finder, fakeRules{}, workspacetest.Tools{}))
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs(append([]string{"--config", "/tmp/gavel.yaml"}, args...))

	require.NoError(t, cmd.Execute())

	var out map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &out))
	return out, buf.String()
}

func TestConfigSaysTheServerOfTheFlagWhichWinsOverTheOneOfGavelYaml(t *testing.T) {
	declared, err := workspace.New(workspacetest.Server(t, "https://file.example", "file-token"), nil)
	require.NoError(t, err)

	out, printed := configOutputWith(t, declared, "--server", "https://flag.example", "--token", "flag-token")

	assert.Equal(t, "https://flag.example", out["server"])
	assert.NotContains(t, printed, "flag-token")
	assert.NotContains(t, printed, "file-token")
}

func TestConfigSaysTheServerOfTheEnvironmentWhenGavelYamlNamesNone(t *testing.T) {
	t.Setenv("GAVEL_SERVER_URL", "https://env.example")
	t.Setenv("GAVEL_TOKEN", "env-token")

	out, printed := configOutputWith(t, workspace.Workspace{})

	assert.Equal(t, "https://env.example", out["server"])
	assert.NotContains(t, printed, "env-token")
}

func TestNewCommandPanicsWithoutTheHandler(t *testing.T) {
	assert.Panics(t, func() { config.NewCommand(workspaceOK, nil) })
}

func TestConfigOfAWorkspaceWithoutADeclarationSaysItIsNotDeclared(t *testing.T) {
	read := &fs.PathError{Op: "open", Path: "/tmp/ws/.gavel/gavel.yaml", Err: fs.ErrNotExist}
	finder := fakeFinder{err: loaddeclaration.NewDeclarationError("/tmp/ws/.gavel/gavel.yaml", fmt.Errorf("read gavel config: /tmp/ws/.gavel/gavel.yaml: %w", read))}
	handler := loaddeclaration.NewHandler(finder, fakeRules{}, workspacetest.Tools{})
	cmd := config.NewCommand(workspaceOK, handler)
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetArgs([]string{})

	err := cmd.Execute()

	require.Error(t, err)
	assert.Equal(t, ".gavel/gavel.yaml not found: this workspace is not declared; run gavel init to create it", err.Error())
}

func TestConfigRefusesAnEmptyConfigPath(t *testing.T) {
	gs := newGavelspace(t, "myrepo")
	proj := newProject(t, "core", "//core/...")
	finder := fakeFinder{declaration: loaddeclaration.Found{TenantID: gs.TenantID(), Declaration: workspacetest.Declaration(t, gs.ID().String(), workspace.Workspace{}, proj)}}
	handler := loaddeclaration.NewHandler(finder, fakeRules{gate: codeQualityGate}, workspacetest.Tools{})
	cmd := config.NewCommand(workspaceOK, handler)
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetArgs([]string{"--config", ""})

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "config path was given empty")
}
