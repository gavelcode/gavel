package projects_test

import (
	"bytes"
	"context"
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
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/archpolicy"
	"github.com/usegavel/gavel/core/gavelspace/gavelspacetest"
	"github.com/usegavel/gavel/core/gavelspace/userinterface/cli/projects"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	"github.com/usegavel/gavel/core/project/projecttest"
)

var testUUID = uuid.MustParse("11111111-1111-1111-1111-111111111111")

type fakeFinder struct {
	gavelspace gavelspaceagg.Gavelspace
	projects   []projectagg.Project
	err        error
}

func (f fakeFinder) LoadFromConfig(_ string) (gavelspaceagg.Gavelspace, []projectagg.Project, error) {
	return f.gavelspace, f.projects, f.err
}

type fakeSummary struct {
	findings   int
	violations int
	err        error
}

func (f fakeSummary) CountsOf(_ context.Context, _, _ string) (int, int, error) {
	return f.findings, f.violations, f.err
}

func workspaceOK() (string, error)   { return "/tmp/ws", nil }
func workspaceFail() (string, error) { return "", errors.New("no workspace") }

func newGavelspace(t *testing.T, name string) gavelspaceagg.Gavelspace {
	t.Helper()
	gs, err := gavelspaceagg.NewGavelspace(tenant.LocalTenantID, gavelspacetest.ID(t, name))
	require.NoError(t, err)
	return gs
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
	scope, err := projectvo.NewScope(projecttest.TargetPattern(t, pattern), nil)
	require.NoError(t, err)
	proj, err := projectagg.ReconstituteProject(
		projectvo.NewProjectID(testUUID),
		tenant.LocalTenantID,
		name+"-key", name, "main",
		scope, projectvo.Tooling{}, gate, nil, 1,
	)
	require.NoError(t, err)
	return proj
}

func newProjectWithArchPolicy(t *testing.T, name, pattern string) projectagg.Project {
	t.Helper()
	domainLayer, err := archpolicy.NewLayer("domain", []string{"**/domain/**"})
	require.NoError(t, err)
	infraLayer, err := archpolicy.NewLayer("infrastructure", []string{"**/infrastructure/**"})
	require.NoError(t, err)
	denyRule, err := archpolicy.NewDenyRule("domain-isolation", "domain", []string{"infrastructure"})
	require.NoError(t, err)
	policy, err := archpolicy.NewPolicy([]archpolicy.Layer{domainLayer, infraLayer}, []archpolicy.DenyRule{denyRule}, false)
	require.NoError(t, err)
	scope, err := projectvo.NewScope(projecttest.TargetPattern(t, pattern), nil)
	require.NoError(t, err)
	proj, err := projectagg.ReconstituteProject(
		projectvo.NewProjectID(testUUID),
		tenant.LocalTenantID,
		name+"-key", name, "main",
		scope, projectvo.Tooling{}, gatepolicy.Policy{}, &policy, 1,
	)
	require.NoError(t, err)
	return proj
}

func TestProjectsOutputsJSON(t *testing.T) {
	gs := newGavelspace(t, "myrepo")
	proj := newProjectWithGate(t, "core", "//core/...")
	finder := fakeFinder{gavelspace: gs, projects: []projectagg.Project{proj}}
	handler := loadgavelspace.NewHandler(finder)

	cmd := projects.NewCommand(workspaceOK, handler, fakeSummary{})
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
}

func TestProjectsReportsTheBaselineCounts(t *testing.T) {
	gs := newGavelspace(t, "myrepo")
	proj := newProjectWithGate(t, "core", "//core/...")
	handler := loadgavelspace.NewHandler(fakeFinder{gavelspace: gs, projects: []projectagg.Project{proj}})

	cmd := projects.NewCommand(workspaceOK, handler, fakeSummary{findings: 12, violations: 3})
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

func TestProjectsWorkspaceResolverError(t *testing.T) {
	handler := loadgavelspace.NewHandler(fakeFinder{})
	cmd := projects.NewCommand(workspaceFail, handler, fakeSummary{})
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{})

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "no workspace")
}

func TestProjectsHandlerError(t *testing.T) {
	finder := fakeFinder{err: errors.New("bad config")}
	handler := loadgavelspace.NewHandler(finder)

	cmd := projects.NewCommand(workspaceOK, handler, fakeSummary{})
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
	finder := fakeFinder{gavelspace: gs}
	handler := loadgavelspace.NewHandler(finder)

	resolver := func() (string, error) { return dir, nil }
	cmd := projects.NewCommand(resolver, handler, fakeSummary{})
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{})

	require.NoError(t, cmd.Execute())
}

func TestProjectsResolvesConfigPathFromRoot(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "gavel.yaml"), []byte("name: test"), 0o644))

	gs := newGavelspace(t, "test")
	finder := fakeFinder{gavelspace: gs}
	handler := loadgavelspace.NewHandler(finder)

	resolver := func() (string, error) { return dir, nil }
	cmd := projects.NewCommand(resolver, handler, fakeSummary{})
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{})

	require.NoError(t, cmd.Execute())
}

func TestProjectsFallsBackToGavelDirPath(t *testing.T) {
	dir := t.TempDir()
	finder := fakeFinder{err: errors.New("not found")}
	handler := loadgavelspace.NewHandler(finder)

	resolver := func() (string, error) { return dir, nil }
	cmd := projects.NewCommand(resolver, handler, fakeSummary{})
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{})

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "load config")
}

func TestProjectsIncludesArchitecturePolicy(t *testing.T) {
	gs := newGavelspace(t, "myrepo")
	proj := newProjectWithArchPolicy(t, "core", "//core/...")
	finder := fakeFinder{gavelspace: gs, projects: []projectagg.Project{proj}}
	handler := loadgavelspace.NewHandler(finder)

	cmd := projects.NewCommand(workspaceOK, handler, fakeSummary{})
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

func TestRegisterFlagsBindsConfigFlag(t *testing.T) {
	cmd := &cobra.Command{}
	opts := &projects.Options{}

	projects.RegisterFlags(cmd, opts)

	assert.NotNil(t, cmd.Flags().Lookup("config"))
}

func TestProjectsFailsWhenTheBaselineCannotBeRead(t *testing.T) {
	gs := newGavelspace(t, "test")
	proj := newProjectWithGate(t, "core", "//core/...")
	handler := loadgavelspace.NewHandler(fakeFinder{gavelspace: gs, projects: []projectagg.Project{proj}})
	cmd := projects.NewCommand(workspaceOK, handler, fakeSummary{err: errors.New("db down")})
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"--config", "/tmp/gavel.yaml"})

	err := cmd.Execute()

	require.ErrorContains(t, err, "db down")
	require.ErrorContains(t, err, "core")
	assert.NotContains(t, buf.String(), `"projects"`)
}
