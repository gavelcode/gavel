package projects_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	gavelspaceagg "github.com/usegavel/gavel/core/project/domain/aggregates/gavelspace"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/projecttest"
	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
	"github.com/usegavel/gavel/core/workspace/application/openworkspace"
	"github.com/usegavel/gavel/core/workspace/application/registerdeclared"
	"github.com/usegavel/gavel/core/workspace/application/showprojects"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/analysisplan"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/archpolicy"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/declaredproject"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/workspace"
	"github.com/usegavel/gavel/core/workspace/userinterface/cli/projects"
	"github.com/usegavel/gavel/core/workspace/workspacetest"
)

type fakeFinder struct {
	declaration loaddeclaration.Found
	err         error
}

func (f fakeFinder) Load(_, _ string) (loaddeclaration.Found, error) {
	return f.declaration, f.err
}

type fakeSummary struct {
	findings        int
	violations      int
	known           bool
	findingsKnown   bool
	violationsKnown bool
	err             error
	failing         string
	asked           *[]string
}

func (f fakeSummary) CountsOf(_ context.Context, _ tenant.TenantID, projectID projectvo.ProjectID) (showprojects.Counts, error) {
	if f.asked != nil {
		*f.asked = append(*f.asked, projectID.String())
	}
	counts := showprojects.Counts{Findings: f.findings, Violations: f.violations, Known: f.known, FindingsKnown: f.findingsKnown, ViolationsKnown: f.violationsKnown}
	if f.err != nil && (f.failing == "" || f.failing == projectID.String()) {
		return showprojects.Counts{}, f.err
	}
	return counts, nil
}

func idOf(name string) string { return uuid.NewSHA1(uuid.NameSpaceOID, []byte(name)).String() }

type fakeRules struct{}

func (fakeRules) Preview(_ tenant.TenantID, declared declaredproject.Project) (loaddeclaration.ProjectDraft, error) {
	rules := []loaddeclaration.GateRuleView{{Subtype: "code_quality", Strategy: "count_by_severity"}}
	return loaddeclaration.ProjectDraft{Key: declared.Key(), DefaultBranch: "main", GateRules: rules}, nil
}

type fakeRegistry struct {
	err error
}

func (f fakeRegistry) Register(_ context.Context, _ tenant.TenantID, declared declaredproject.Project) (registerdeclared.Registered, error) {
	if f.err != nil {
		return registerdeclared.Registered{}, f.err
	}
	return registerdeclared.Registered{ID: idOf(declared.Name()), Key: declared.Key()}, nil
}

func workspaceOK() (string, error)   { return "/tmp/ws", nil }
func workspaceFail() (string, error) { return "", errors.New("no workspace") }

func newGavelspace(t *testing.T, name string) gavelspaceagg.Gavelspace {
	t.Helper()
	gs, err := gavelspaceagg.NewGavelspace(tenant.LocalTenantID, projecttest.GavelspaceID(t, name), projecttest.Moment)
	require.NoError(t, err)
	return gs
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

func handlersOf(finder fakeFinder, registry fakeRegistry) *openworkspace.Handler {
	return openworkspace.NewHandler(loaddeclaration.NewHandler(finder, fakeRules{}, workspacetest.Tools{}), registerdeclared.NewHandler(registry))
}

func governedWorkspace(t *testing.T) workspace.Workspace {
	t.Helper()
	domainLayer, err := archpolicy.NewLayer("domain", []string{"**/domain/**"})
	require.NoError(t, err)
	infraLayer, err := archpolicy.NewLayer("infrastructure", []string{"**/infrastructure/**"})
	require.NoError(t, err)
	denyRule, err := archpolicy.NewDenyRule("domain-isolation", "domain", []string{"infrastructure"})
	require.NoError(t, err)
	policy, err := archpolicy.NewPolicy([]archpolicy.Layer{domainLayer, infraLayer}, []archpolicy.DenyRule{denyRule}, false)
	require.NoError(t, err)
	return workspace.Workspace{}.GovernedBy(policy)
}

func TestProjectsOutputsJSON(t *testing.T) {
	gs := newGavelspace(t, "myrepo")
	proj := newProject(t, "core", "//core/...")
	finder := fakeFinder{declaration: loaddeclaration.Found{TenantID: gs.TenantID(), Declaration: workspacetest.Declaration(t, gs.ID().String(), workspace.Workspace{}, proj)}}
	open := handlersOf(finder, fakeRegistry{})

	cmd := projects.NewCommand(workspaceOK, showprojects.NewHandler(open, fakeSummary{}))
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"--config", "/tmp/gavel.yaml"})

	err := cmd.Execute()

	require.NoError(t, err)
	var out map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &out))
	list := out["projects"].([]any)
	require.Len(t, list, 1)
	p := list[0].(map[string]any)
	assert.Equal(t, "core", p["name"])
	assert.Equal(t, "//core/...", p["pattern"])
	gate := p["quality_gate"].(map[string]any)
	rules := gate["rules"].([]any)
	require.Len(t, rules, 1)
	assert.Equal(t, "code_quality", rules[0].(map[string]any)["subtype"])
	assert.Equal(t, "count_by_severity", rules[0].(map[string]any)["strategy"])
}

func TestProjectsReportsTheBaselineCounts(t *testing.T) {
	gs := newGavelspace(t, "myrepo")
	proj := newProject(t, "core", "//core/...")
	open := handlersOf(fakeFinder{declaration: loaddeclaration.Found{TenantID: gs.TenantID(), Declaration: workspacetest.Declaration(t, gs.ID().String(), workspace.Workspace{}, proj)}}, fakeRegistry{})

	cmd := projects.NewCommand(workspaceOK, showprojects.NewHandler(open, fakeSummary{findings: 12, violations: 3, known: true, findingsKnown: true, violationsKnown: true}))
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"--config", "/tmp/gavel.yaml"})

	require.NoError(t, cmd.Execute())

	var out struct {
		Projects []struct {
			Baseline struct {
				FindingsCount   int `json:"findings_count"`
				ViolationsCount int `json:"violations_count"`
			} `json:"baseline"`
		} `json:"projects"`
	}
	require.NoError(t, json.Unmarshal(buf.Bytes(), &out))
	require.Len(t, out.Projects, 1)
	assert.Equal(t, 12, out.Projects[0].Baseline.FindingsCount)
	assert.Equal(t, 3, out.Projects[0].Baseline.ViolationsCount)
}

func TestProjectsAsksForTheBaselineOfTheProjectsItRegistered(t *testing.T) {
	gs := newGavelspace(t, "myrepo")
	open := handlersOf(fakeFinder{declaration: loaddeclaration.Found{TenantID: gs.TenantID(), Declaration: workspacetest.Declaration(t, gs.ID().String(), workspace.Workspace{}, newProject(t, "core", "//core/..."), newProject(t, "web", "//web/..."))}}, fakeRegistry{})
	var asked []string
	cmd := projects.NewCommand(workspaceOK, showprojects.NewHandler(open, fakeSummary{asked: &asked}))
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"--config", "/tmp/gavel.yaml"})

	require.NoError(t, cmd.Execute())

	assert.Equal(t, []string{idOf("core"), idOf("web")}, asked)
}

func TestProjectsReportsAProjectThatCouldNotBeRegistered(t *testing.T) {
	gs := newGavelspace(t, "myrepo")
	open := handlersOf(fakeFinder{declaration: loaddeclaration.Found{TenantID: gs.TenantID(), Declaration: workspacetest.Declaration(t, gs.ID().String(), workspace.Workspace{}, newProject(t, "core", "//core/..."))}}, fakeRegistry{err: errors.New("duplicate project key: core")})
	cmd := projects.NewCommand(workspaceOK, showprojects.NewHandler(open, fakeSummary{}))
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"--config", "/tmp/gavel.yaml"})

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "load config")
	assert.Contains(t, err.Error(), "duplicate project key: core")
}

func TestProjectsWorkspaceResolverError(t *testing.T) {
	open := handlersOf(fakeFinder{}, fakeRegistry{})
	cmd := projects.NewCommand(workspaceFail, showprojects.NewHandler(open, fakeSummary{}))
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{})

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "no workspace")
}

func TestProjectsHandlerError(t *testing.T) {
	finder := fakeFinder{err: errors.New("bad config")}
	open := handlersOf(finder, fakeRegistry{})

	cmd := projects.NewCommand(workspaceOK, showprojects.NewHandler(open, fakeSummary{}))
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"--config", "/tmp/gavel.yaml"})

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "load config")
}

func TestProjectsResolvesConfigPathFromGavelDir(t *testing.T) {
	dir := t.TempDir()
	gavelDir := filepath.Join(dir, ".gavel")
	require.NoError(t, os.MkdirAll(gavelDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(gavelDir, "gavel.yaml"), []byte("name: test"), 0o644))

	gs := newGavelspace(t, "test")
	finder := fakeFinder{declaration: loaddeclaration.Found{TenantID: gs.TenantID(), Declaration: workspacetest.Declaration(t, gs.ID().String(), workspace.Workspace{}, newProject(t, "core", "//core/..."))}}
	open := handlersOf(finder, fakeRegistry{})

	resolver := func() (string, error) { return dir, nil }
	cmd := projects.NewCommand(resolver, showprojects.NewHandler(open, fakeSummary{}))
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{})

	require.NoError(t, cmd.Execute())
}

func TestProjectsResolvesConfigPathFromRoot(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "gavel.yaml"), []byte("name: test"), 0o644))

	gs := newGavelspace(t, "test")
	finder := fakeFinder{declaration: loaddeclaration.Found{TenantID: gs.TenantID(), Declaration: workspacetest.Declaration(t, gs.ID().String(), workspace.Workspace{}, newProject(t, "core", "//core/..."))}}
	open := handlersOf(finder, fakeRegistry{})

	resolver := func() (string, error) { return dir, nil }
	cmd := projects.NewCommand(resolver, showprojects.NewHandler(open, fakeSummary{}))
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{})

	require.NoError(t, cmd.Execute())
}

func TestProjectsFallsBackToGavelDirPath(t *testing.T) {
	dir := t.TempDir()
	finder := fakeFinder{err: errors.New("not found")}
	open := handlersOf(finder, fakeRegistry{})

	resolver := func() (string, error) { return dir, nil }
	cmd := projects.NewCommand(resolver, showprojects.NewHandler(open, fakeSummary{}))
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{})

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "load config")
}

func TestProjectsIncludesArchitecturePolicy(t *testing.T) {
	gs := newGavelspace(t, "myrepo")
	proj := newProject(t, "core", "//core/...")
	finder := fakeFinder{declaration: loaddeclaration.Found{TenantID: gs.TenantID(), Declaration: workspacetest.Declaration(t, gs.ID().String(), governedWorkspace(t), proj)}}
	open := handlersOf(finder, fakeRegistry{})

	cmd := projects.NewCommand(workspaceOK, showprojects.NewHandler(open, fakeSummary{}))
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"--config", "/tmp/gavel.yaml"})

	err := cmd.Execute()

	require.NoError(t, err)
	var out map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &out))
	arch := out["architecture"].(map[string]any)
	layers := arch["layers"].([]any)
	require.Len(t, layers, 2)
	assert.Equal(t, "domain", layers[0].(map[string]any)["name"])
	denyRules := arch["deny_rules"].([]any)
	require.Len(t, denyRules, 1)
	assert.Equal(t, "domain-isolation", denyRules[0].(map[string]any)["name"])
}

func projectsOutputOf(t *testing.T, declared workspace.Workspace) map[string]any {
	t.Helper()
	gs := newGavelspace(t, "myrepo")
	proj := newProject(t, "core", "//core/...")
	finder := fakeFinder{declaration: loaddeclaration.Found{TenantID: gs.TenantID(), Declaration: workspacetest.Declaration(t, gs.ID().String(), declared, proj)}}
	open := handlersOf(finder, fakeRegistry{})
	cmd := projects.NewCommand(workspaceOK, showprojects.NewHandler(open, fakeSummary{}))
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"--config", "/tmp/gavel.yaml"})

	require.NoError(t, cmd.Execute())

	var out map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &out))
	return out
}

func TestProjectsSaysWhichServerJudgesWhenGavelYamlNamesOne(t *testing.T) {
	declared, err := workspace.New(workspacetest.Server(t, "https://gavel.example", "token"), nil)
	require.NoError(t, err)

	out := projectsOutputOf(t, declared)

	assert.Equal(t, "https://gavel.example", out["server"])
	assert.NotContains(t, out, "token")
}

func TestProjectsOmitsTheServerWhenGavelYamlNamesNone(t *testing.T) {
	out := projectsOutputOf(t, workspace.Workspace{})

	assert.NotContains(t, out, "server")
}

func TestRegisterFlagsBindsConfigFlag(t *testing.T) {
	cmd := &cobra.Command{}
	opts := &projects.Options{}

	projects.RegisterFlags(cmd, opts)

	assert.NotNil(t, cmd.Flags().Lookup("config"))
}

func TestProjectsFailsWhenTheBaselineCannotBeReadButPrintsTheDocument(t *testing.T) {
	gs := newGavelspace(t, "test")
	proj := newProject(t, "core", "//core/...")
	open := handlersOf(fakeFinder{declaration: loaddeclaration.Found{TenantID: gs.TenantID(), Declaration: workspacetest.Declaration(t, gs.ID().String(), workspace.Workspace{}, proj)}}, fakeRegistry{})
	cmd := projects.NewCommand(workspaceOK, showprojects.NewHandler(open, fakeSummary{err: errors.New("db down")}))
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"--config", "/tmp/gavel.yaml"})

	err := cmd.Execute()

	require.ErrorContains(t, err, "db down")
	require.ErrorContains(t, err, "core")
	assert.Contains(t, buf.String(), `"baseline_error": "db down"`)
}

func TestProjectsSaysWhichBaselineCannotBeReadAndStillAnswersTheOthers(t *testing.T) {
	gs := newGavelspace(t, "test")
	open := handlersOf(fakeFinder{declaration: loaddeclaration.Found{TenantID: gs.TenantID(), Declaration: workspacetest.Declaration(t, gs.ID().String(), workspace.Workspace{}, newProject(t, "core", "//core/..."), newProject(t, "web", "//web/..."))}}, fakeRegistry{})
	cmd := projects.NewCommand(workspaceOK, showprojects.NewHandler(open, fakeSummary{findings: 7, known: true, findingsKnown: true, err: errors.New("db down"), failing: idOf("core")}))
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SilenceUsage = true
	cmd.SetArgs([]string{"--config", "/tmp/gavel.yaml"})

	err := cmd.Execute()

	require.ErrorContains(t, err, "core")
	var out struct {
		Projects []struct {
			Name          string `json:"name"`
			BaselineError string `json:"baseline_error"`
			Baseline      struct {
				Known         bool `json:"known"`
				FindingsCount *int `json:"findings_count"`
			} `json:"baseline"`
		} `json:"projects"`
	}
	require.NoError(t, json.Unmarshal(buf.Bytes(), &out))
	require.Len(t, out.Projects, 2)
	assert.Equal(t, "db down", out.Projects[0].BaselineError)
	assert.False(t, out.Projects[0].Baseline.Known)
	assert.Nil(t, out.Projects[0].Baseline.FindingsCount)
	assert.Empty(t, out.Projects[1].BaselineError)
	require.NotNil(t, out.Projects[1].Baseline.FindingsCount)
	assert.Equal(t, 7, *out.Projects[1].Baseline.FindingsCount)
}

type failingArchLoader struct{ err error }

func (l failingArchLoader) LoadPolicy(string) (archpolicy.Policy, error) {
	return archpolicy.Policy{}, l.err
}

func TestProjectsTellsAnArchitecturePolicyThatCannotBeRead(t *testing.T) {
	gs := newGavelspace(t, "myrepo")
	proj := newProject(t, "core", "//core/...")
	finder := fakeFinder{declaration: loaddeclaration.Found{TenantID: gs.TenantID(), Declaration: workspacetest.Declaration(t, gs.ID().String(), workspace.Workspace{}, proj)}}
	load := loaddeclaration.NewHandler(finder, fakeRules{}, workspacetest.Tools{}, loaddeclaration.WithArchPolicyLoader(failingArchLoader{err: errors.New(`rule domain-isolation: unknown layer "domein"`)}))
	cmd := projects.NewCommand(workspaceOK, showprojects.NewHandler(openworkspace.NewHandler(load, registerdeclared.NewHandler(fakeRegistry{})), fakeSummary{}))
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{})

	require.NoError(t, cmd.Execute())

	var out map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &out))
	assert.Contains(t, out["architecture_error"], `unknown layer "domein"`)
	assert.Equal(t, []any{"core"}, out["unjudgeable_projects"])
	assert.Equal(t, "gavel judge does not run for any project until it is fixed", out["architecture_stops"])
	assert.NotContains(t, out, "architecture")
}

func TestProjectsWithoutAnArchitectureFileSaysNothingAboutIt(t *testing.T) {
	gs := newGavelspace(t, "myrepo")
	proj := newProject(t, "core", "//core/...")
	finder := fakeFinder{declaration: loaddeclaration.Found{TenantID: gs.TenantID(), Declaration: workspacetest.Declaration(t, gs.ID().String(), workspace.Workspace{}, proj)}}
	load := loaddeclaration.NewHandler(finder, fakeRules{}, workspacetest.Tools{}, loaddeclaration.WithArchPolicyLoader(failingArchLoader{err: loaddeclaration.ErrNoArchPolicy}))
	cmd := projects.NewCommand(workspaceOK, showprojects.NewHandler(openworkspace.NewHandler(load, registerdeclared.NewHandler(fakeRegistry{})), fakeSummary{}))
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{})

	require.NoError(t, cmd.Execute())

	var out map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &out))
	assert.NotContains(t, out, "architecture_error")
	assert.NotContains(t, out, "unjudgeable_projects")
	assert.NotContains(t, out, "architecture_stops")
	assert.NotContains(t, out, "architecture")
}

func TestProjectsSaysWhetherTheArchitecturePolicyChecksCycles(t *testing.T) {
	space := newGavelspace(t, "myrepo")
	proj := newProject(t, "core", "//core/...")
	layer, err := archpolicy.NewLayer("domain", []string{"d/..."})
	require.NoError(t, err)
	policy, err := archpolicy.NewPolicy([]archpolicy.Layer{layer}, nil, true)
	require.NoError(t, err)
	finder := fakeFinder{declaration: loaddeclaration.Found{TenantID: space.TenantID(), Declaration: workspacetest.Declaration(t, space.ID().String(), workspace.Workspace{}.GovernedBy(policy), proj)}}
	open := handlersOf(finder, fakeRegistry{})
	cmd := projects.NewCommand(workspaceOK, showprojects.NewHandler(open, fakeSummary{}))
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{})

	require.NoError(t, cmd.Execute())

	var out map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &out))
	assert.Equal(t, true, out["architecture"].(map[string]any)["detect_cycles"])
}

type demandingRules struct{}

func (demandingRules) Preview(_ tenant.TenantID, declared declaredproject.Project) (loaddeclaration.ProjectDraft, error) {
	resolved := 2
	delta := 0.0
	rules := []loaddeclaration.GateRuleView{
		{Subtype: "code_quality", Strategy: "count_by_severity", Thresholds: map[string]float64{"maxError": 0}, MinResolved: &resolved},
		{Subtype: "coverage", Strategy: "min_percentage", Thresholds: map[string]float64{"min": 90}, MinDelta: &delta},
		{Subtype: "license", Strategy: "forbidden_list", Forbidden: []string{"GPL-3.0"}},
	}
	return loaddeclaration.ProjectDraft{Key: declared.Key(), DefaultBranch: "main", GateRules: rules}, nil
}

func TestProjectsTellsWhatEachRuleOfTheGateAsksFor(t *testing.T) {
	gs := newGavelspace(t, "myrepo")
	proj := newProject(t, "core", "//core/...")
	finder := fakeFinder{declaration: loaddeclaration.Found{TenantID: gs.TenantID(), Declaration: workspacetest.Declaration(t, gs.ID().String(), workspace.Workspace{}, proj)}}
	handler := loaddeclaration.NewHandler(finder, demandingRules{}, workspacetest.Tools{})
	cmd := projects.NewCommand(workspaceOK, showprojects.NewHandler(openworkspace.NewHandler(handler, registerdeclared.NewHandler(fakeRegistry{})), fakeSummary{}))
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{})

	require.NoError(t, cmd.Execute())

	var out map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &out))
	rules := out["projects"].([]any)[0].(map[string]any)["quality_gate"].(map[string]any)["rules"].([]any)
	require.Len(t, rules, 3)
	quality := rules[0].(map[string]any)
	assert.Equal(t, map[string]any{"max_error": float64(0)}, quality["thresholds"])
	assert.Equal(t, float64(2), quality["min_resolved"])
	coverage := rules[1].(map[string]any)
	assert.Equal(t, map[string]any{"min": float64(90)}, coverage["thresholds"])
	assert.Contains(t, coverage, "min_delta")
	assert.Equal(t, float64(0), coverage["min_delta"])
	assert.Equal(t, []any{"GPL-3.0"}, rules[2].(map[string]any)["forbidden"])
}

func TestProjectsMarksTheLayersThatAreLibraries(t *testing.T) {
	domain, err := archpolicy.NewLayer("domain", []string{"internal/domain/..."})
	require.NoError(t, err)
	sql, err := archpolicy.NewLayer("sql", []string{"database/sql/..."})
	require.NoError(t, err)
	rule, err := archpolicy.NewDenyRule("no-sql", "domain", []string{"sql"})
	require.NoError(t, err)
	policy, err := archpolicy.NewPolicy([]archpolicy.Layer{domain, sql}, []archpolicy.DenyRule{rule}, false)
	require.NoError(t, err)
	applied, err := policy.AppliedTo(func(yield func(string) bool) { yield("internal/domain") })
	require.NoError(t, err)

	out := projectsOutputOf(t, workspace.Workspace{}.GovernedBy(applied))

	layers := out["architecture"].(map[string]any)["layers"].([]any)
	require.Len(t, layers, 2)
	assert.NotContains(t, layers[0].(map[string]any), "library")
	assert.Equal(t, true, layers[1].(map[string]any)["library"])
}

func projectsOutputWith(t *testing.T, declared workspace.Workspace, args ...string) (map[string]any, string) {
	t.Helper()
	gs := newGavelspace(t, "myrepo")
	finder := fakeFinder{declaration: loaddeclaration.Found{TenantID: gs.TenantID(), Declaration: workspacetest.Declaration(t, gs.ID().String(), declared, newProject(t, "core", "//core/..."))}}
	cmd := projects.NewCommand(workspaceOK, showprojects.NewHandler(handlersOf(finder, fakeRegistry{}), fakeSummary{}))
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs(append([]string{"--config", "/tmp/gavel.yaml"}, args...))

	require.NoError(t, cmd.Execute())

	var out map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &out))
	return out, buf.String()
}

func TestProjectsSaysTheServerOfTheFlagWhichWinsOverTheOneOfGavelYaml(t *testing.T) {
	declared, err := workspace.New(workspacetest.Server(t, "https://file.example", "file-token"), nil)
	require.NoError(t, err)

	out, printed := projectsOutputWith(t, declared, "--server", "https://flag.example", "--token", "flag-token")

	assert.Equal(t, "https://flag.example", out["server"])
	assert.NotContains(t, printed, "flag-token")
	assert.NotContains(t, printed, "file-token")
}

func TestProjectsSaysTheServerOfTheEnvironmentWhenGavelYamlNamesNone(t *testing.T) {
	t.Setenv("GAVEL_SERVER_URL", "https://env.example")
	t.Setenv("GAVEL_TOKEN", "env-token")

	out, printed := projectsOutputWith(t, workspace.Workspace{})

	assert.Equal(t, "https://env.example", out["server"])
	assert.NotContains(t, printed, "env-token")
}

func baselineOf(t *testing.T, summary fakeSummary) map[string]any {
	t.Helper()
	gs := newGavelspace(t, "myrepo")
	finder := fakeFinder{declaration: loaddeclaration.Found{TenantID: gs.TenantID(), Declaration: workspacetest.Declaration(t, gs.ID().String(), workspace.Workspace{}, newProject(t, "core", "//core/..."))}}
	cmd := projects.NewCommand(workspaceOK, showprojects.NewHandler(handlersOf(finder, fakeRegistry{}), summary))
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"--config", "/tmp/gavel.yaml"})

	require.NoError(t, cmd.Execute())

	var out map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &out))
	return out["projects"].([]any)[0].(map[string]any)["baseline"].(map[string]any)
}

func TestProjectsSaysWhetherTheBaselineIsKnown(t *testing.T) {
	assert.Equal(t, true, baselineOf(t, fakeSummary{known: true})["known"])
	assert.Equal(t, false, baselineOf(t, fakeSummary{})["known"])
}

func TestProjectsSaysWhichKindsTheBaselineKnows(t *testing.T) {
	both := baselineOf(t, fakeSummary{known: true, findingsKnown: true, violationsKnown: true})
	assert.Equal(t, true, both["findings_known"])
	assert.Equal(t, true, both["violations_known"])

	onlyCoverage := baselineOf(t, fakeSummary{known: true})
	assert.Equal(t, false, onlyCoverage["findings_known"])
	assert.Equal(t, false, onlyCoverage["violations_known"])
}

func TestNewCommandPanicsWithoutItsHandler(t *testing.T) {
	assert.Panics(t, func() { projects.NewCommand(workspaceOK, nil) })
}

func TestProjectsOfAWorkspaceWithoutADeclarationSaysItIsNotDeclaredOnce(t *testing.T) {
	read := &fs.PathError{Op: "open", Path: "/tmp/ws/.gavel/gavel.yaml", Err: fs.ErrNotExist}
	open := handlersOf(fakeFinder{err: loaddeclaration.NewDeclarationError("/tmp/ws/.gavel/gavel.yaml", fmt.Errorf("read gavel config: /tmp/ws/.gavel/gavel.yaml: %w", read))}, fakeRegistry{})
	cmd := projects.NewCommand(workspaceOK, showprojects.NewHandler(open, fakeSummary{}))
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetArgs([]string{})

	err := cmd.Execute()

	require.Error(t, err)
	assert.Equal(t, ".gavel/gavel.yaml not found: this workspace is not declared; run gavel init to create it", err.Error())
}

func TestProjectsRefusesAnEmptyConfigPath(t *testing.T) {
	gs := newGavelspace(t, "myrepo")
	proj := newProject(t, "core", "//core/...")
	finder := fakeFinder{declaration: loaddeclaration.Found{TenantID: gs.TenantID(), Declaration: workspacetest.Declaration(t, gs.ID().String(), workspace.Workspace{}, proj)}}
	cmd := projects.NewCommand(workspaceOK, showprojects.NewHandler(handlersOf(finder, fakeRegistry{}), fakeSummary{}))
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetArgs([]string{"--config", ""})

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "config path was given empty")
}
