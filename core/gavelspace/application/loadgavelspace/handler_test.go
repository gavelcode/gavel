package loadgavelspace_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
	gavelspaceagg "github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	gavelspacevo "github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/analysisplan"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/archpolicy"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/workspace"
	"github.com/usegavel/gavel/core/gavelspace/gavelspacetest"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	"github.com/usegavel/gavel/core/project/projecttest"
)

type fakeFinder struct {
	declaration loadgavelspace.Declaration
	err         error
}

func (f *fakeFinder) LoadFromConfig(_ string) (loadgavelspace.Declaration, error) {
	return f.declaration, f.err
}

func declare(t *testing.T, name string, projects ...projectagg.Project) loadgavelspace.Declaration {
	t.Helper()
	gavelspace, err := gavelspaceagg.NewGavelspace(tenant.LocalTenantID, gavelspacetest.ID(t, name))
	require.NoError(t, err)
	return loadgavelspace.Declaration{Gavelspace: gavelspace, Projects: projects}
}

func declareWithPlans(t *testing.T, name string, server gavelspacevo.ServerConfig, bazelConfigs []string, plans map[projectvo.ProjectID]analysisplan.Plan, projects ...projectagg.Project) loadgavelspace.Declaration {
	t.Helper()
	declaration := declare(t, name, projects...)
	declared, err := workspace.New(server, bazelConfigs, plans)
	require.NoError(t, err)
	declaration.Workspace = declared
	return declaration
}

func newCore(t *testing.T) projectagg.Project {
	t.Helper()
	project, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, "core"), projecttest.Name(t, "core"), projecttest.TargetPattern(t, "//core/..."), projecttest.Moment)
	require.NoError(t, err)
	return project
}

func planOf(t *testing.T, project projectagg.Project, excludes []string, selection map[string][]string, bridges []analysisplan.Bridge) analysisplan.Plan {
	t.Helper()
	parsed := make([]projectvo.TargetPattern, 0, len(excludes))
	for _, exclude := range excludes {
		parsed = append(parsed, projecttest.TargetPattern(t, exclude))
	}
	scope, err := analysisplan.NewScope(project.Pattern(), parsed)
	require.NoError(t, err)
	plan, err := analysisplan.NewPlan(scope, selection, bridges, analysisplan.CoverageOptions{})
	require.NoError(t, err)
	return plan
}

func TestExecute_ViewCarriesTheGavelspaceAndTheProjects(t *testing.T) {
	core := newCore(t)
	declaration := declareWithPlans(t, "myrepo", gavelspacevo.NewServerConfig("https://gavel.dev", "tok"), []string{"remote"}, nil, core)
	h := loadgavelspace.NewHandler(&fakeFinder{declaration: declaration})
	q, err := loadgavelspace.NewQuery("/path/to/gavel.yaml")
	require.NoError(t, err)

	result, err := h.Execute(context.Background(), q)

	require.NoError(t, err)
	assert.Equal(t, "myrepo", result.View.GavelspaceName)
	assert.Equal(t, tenant.LocalTenantID.String(), result.View.TenantID)
	assert.Equal(t, "https://gavel.dev", result.View.ServerURL)
	assert.Equal(t, "tok", result.View.ServerToken)
	assert.Equal(t, []string{"remote"}, result.View.BazelConfigs)
	require.Len(t, result.View.Projects, 1)
	assert.Equal(t, "core", result.View.Projects[0].Name)
	assert.Equal(t, core.Key(), result.View.Projects[0].Key)
	assert.Equal(t, []string{"remote"}, result.View.Projects[0].BazelConfigs)
}

func TestExecute_ViewWithoutAPlanKeepsEmptyScopeAndNoSelection(t *testing.T) {
	h := loadgavelspace.NewHandler(&fakeFinder{declaration: declare(t, "myrepo", newCore(t))})
	q, err := loadgavelspace.NewQuery("/path/to/gavel.yaml")
	require.NoError(t, err)

	result, err := h.Execute(context.Background(), q)

	require.NoError(t, err)
	view := result.View.Projects[0]
	assert.NotNil(t, view.ExcludePatterns)
	assert.Empty(t, view.ExcludePatterns)
	assert.Nil(t, view.ToolSelection)
	assert.NotNil(t, view.Bridges)
	assert.Empty(t, view.Bridges)
	assert.NotNil(t, result.View.BazelConfigs)
	assert.Empty(t, result.View.ServerURL)
}

func TestExecute_ViewExposesTheExcludesAndTheSelectionOfThePlan(t *testing.T) {
	p := newCore(t)
	plan := planOf(t, p, []string{"//core/gen/..."}, map[string][]string{"go": {"golangci-lint"}}, nil)
	declaration := declareWithPlans(t, "myrepo", gavelspacevo.ServerConfig{}, nil, map[projectvo.ProjectID]analysisplan.Plan{p.ID(): plan}, p)
	h := loadgavelspace.NewHandler(&fakeFinder{declaration: declaration})
	q, err := loadgavelspace.NewQuery("/path/to/gavel.yaml")
	require.NoError(t, err)

	result, err := h.Execute(context.Background(), q)

	require.NoError(t, err)
	assert.Equal(t, []string{"//core/gen/..."}, result.View.Projects[0].ExcludePatterns)
	assert.Equal(t, map[string][]string{"go": {"golangci-lint"}}, result.View.Projects[0].ToolSelection)
}

func TestExecute_FinderError(t *testing.T) {
	finder := &fakeFinder{err: fmt.Errorf("file not found")}
	h := loadgavelspace.NewHandler(finder)

	q, err := loadgavelspace.NewQuery("/bad/path")
	require.NoError(t, err)

	_, err = h.Execute(context.Background(), q)

	assert.Error(t, err)
}

func TestNewQuery_EmptyPath(t *testing.T) {
	_, err := loadgavelspace.NewQuery("")
	assert.ErrorIs(t, err, loadgavelspace.ErrInvalidQuery)
}

type fakeArchLoader struct {
	policy archpolicy.Policy
	err    error
}

func (f *fakeArchLoader) LoadPolicy(_ string) (archpolicy.Policy, error) {
	return f.policy, f.err
}

type fakeProjectSaver struct {
	saved []projectagg.Project
}

func (f *fakeProjectSaver) Save(_ context.Context, p projectagg.Project) error {
	f.saved = append(f.saved, p)
	return nil
}

func (f *fakeProjectSaver) FindByKey(_ context.Context, _ tenant.TenantID, key string) (projectagg.Project, error) {
	for _, p := range f.saved {
		if p.Key() == key {
			return p, nil
		}
	}
	return projectagg.Project{}, fmt.Errorf("not found: %s", key)
}

type failingProjectSaver struct {
	err error
}

func (f *failingProjectSaver) Save(_ context.Context, _ projectagg.Project) error {
	return f.err
}

func (f *failingProjectSaver) FindByKey(_ context.Context, _ tenant.TenantID, _ string) (projectagg.Project, error) {
	return projectagg.Project{}, fmt.Errorf("not found")
}

func TestExecute_AppliesArchPolicyWhenLoaderProvided(t *testing.T) {
	project, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, "core"), projecttest.Name(t, "core"), projecttest.TargetPattern(t, "//core/..."), projecttest.Moment)
	require.NoError(t, err)

	layer, err := archpolicy.NewLayer("domain", []string{"core/domain/"})
	require.NoError(t, err)
	policy, err := archpolicy.NewPolicy([]archpolicy.Layer{layer}, nil, false)
	require.NoError(t, err)

	finder := &fakeFinder{declaration: declare(t, "test", project)}
	loader := &fakeArchLoader{policy: policy}

	h := loadgavelspace.NewHandler(finder, loadgavelspace.WithArchPolicyLoader(loader))

	q, err := loadgavelspace.NewQuery("/config.yaml", loadgavelspace.WithWorkspace("/workspace"))
	require.NoError(t, err)

	result, err := h.Execute(context.Background(), q)
	require.NoError(t, err)

	require.NotNil(t, result.View.ArchPolicy)
	require.Len(t, result.View.ArchPolicy.Layers, 1)
	assert.Equal(t, "domain", result.View.ArchPolicy.Layers[0].Name)
	assert.Equal(t, []string{"core/domain/"}, result.View.ArchPolicy.Layers[0].Patterns)
}

func TestExecute_SavesProjectsWhenSaverProvided(t *testing.T) {
	project, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, "core"), projecttest.Name(t, "core"), projecttest.TargetPattern(t, "//core/..."), projecttest.Moment)
	require.NoError(t, err)

	finder := &fakeFinder{declaration: declare(t, "test", project)}
	saver := &fakeProjectSaver{}

	h := loadgavelspace.NewHandler(finder, loadgavelspace.WithProjectSaver(saver))

	q, err := loadgavelspace.NewQuery("/config.yaml")
	require.NoError(t, err)

	_, err = h.Execute(context.Background(), q)
	require.NoError(t, err)

	require.Len(t, saver.saved, 1)
	assert.Equal(t, "core", saver.saved[0].Name())
}

func TestExecute_FiltersProjectByName(t *testing.T) {
	coreProject, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, "core"), projecttest.Name(t, "core"), projecttest.TargetPattern(t, "//core/..."), projecttest.Moment)
	require.NoError(t, err)
	webProject, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, "web"), projecttest.Name(t, "web"), projecttest.TargetPattern(t, "//web/..."), projecttest.Moment)
	require.NoError(t, err)

	finder := &fakeFinder{declaration: declare(t, "test", coreProject, webProject)}

	h := loadgavelspace.NewHandler(finder)

	q, err := loadgavelspace.NewQuery("/config.yaml", loadgavelspace.WithProjectFilter("web"))
	require.NoError(t, err)

	result, err := h.Execute(context.Background(), q)
	require.NoError(t, err)

	require.Len(t, result.View.Projects, 1)
	assert.Equal(t, "web", result.View.Projects[0].Name)
}

func TestExecute_FilterNotFoundReturnsError(t *testing.T) {
	project, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, "core"), projecttest.Name(t, "core"), projecttest.TargetPattern(t, "//core/..."), projecttest.Moment)
	require.NoError(t, err)

	finder := &fakeFinder{declaration: declare(t, "test", project)}

	h := loadgavelspace.NewHandler(finder)

	q, err := loadgavelspace.NewQuery("/config.yaml", loadgavelspace.WithProjectFilter("nonexistent"))
	require.NoError(t, err)

	_, err = h.Execute(context.Background(), q)
	assert.ErrorIs(t, err, loadgavelspace.ErrInvalidQuery)
	assert.Contains(t, err.Error(), `project "nonexistent" not found in config`)
	assert.NotContains(t, err.Error(), `"nonexistent"uery`)
}

func TestNewHandlerPanicsOnNilFinder(t *testing.T) {
	assert.Panics(t, func() { loadgavelspace.NewHandler(nil) })
}

func TestExecute_WithLoggerOption(t *testing.T) {
	p, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, "core"), projecttest.Name(t, "core"), projecttest.TargetPattern(t, "//core/..."), projecttest.Moment)
	require.NoError(t, err)

	finder := &fakeFinder{declaration: declare(t, "test", p)}
	h := loadgavelspace.NewHandler(finder, loadgavelspace.WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))))

	q, err := loadgavelspace.NewQuery("/config.yaml")
	require.NoError(t, err)

	result, err := h.Execute(context.Background(), q)
	require.NoError(t, err)
	assert.Len(t, result.View.Projects, 1)
}

func TestExecute_ProjectSaverErrorPropagated(t *testing.T) {
	p, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, "core"), projecttest.Name(t, "core"), projecttest.TargetPattern(t, "//core/..."), projecttest.Moment)
	require.NoError(t, err)

	finder := &fakeFinder{declaration: declare(t, "test", p)}
	saver := &failingProjectSaver{err: fmt.Errorf("disk full")}

	h := loadgavelspace.NewHandler(finder, loadgavelspace.WithProjectSaver(saver))

	q, err := loadgavelspace.NewQuery("/config.yaml")
	require.NoError(t, err)

	_, err = h.Execute(context.Background(), q)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "save project")
}

func TestExecute_ArchLoaderErrorSkipped(t *testing.T) {
	p, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, "core"), projecttest.Name(t, "core"), projecttest.TargetPattern(t, "//core/..."), projecttest.Moment)
	require.NoError(t, err)

	finder := &fakeFinder{declaration: declare(t, "test", p)}
	loader := &fakeArchLoader{err: fmt.Errorf("file not found")}

	h := loadgavelspace.NewHandler(finder, loadgavelspace.WithArchPolicyLoader(loader))

	q, err := loadgavelspace.NewQuery("/config.yaml", loadgavelspace.WithWorkspace("/workspace"))
	require.NoError(t, err)

	result, err := h.Execute(context.Background(), q)
	require.NoError(t, err)
	assert.Nil(t, result.View.ArchPolicy)
}

func TestExecute_ViewExposesProjectBridges(t *testing.T) {
	project, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, "core"), projecttest.Name(t, "core"), projecttest.TargetPattern(t, "//core/..."), projecttest.Moment)
	require.NoError(t, err)
	bridge, err := analysisplan.NewBridge("shellcheck", "//tools/lint:shellcheck.bzl%shellcheck_gavel", ".shellcheck.sarif", []string{"--flag"})
	require.NoError(t, err)
	plan := planOf(t, project, nil, nil, []analysisplan.Bridge{bridge})
	declaration := declareWithPlans(t, "myrepo", gavelspacevo.ServerConfig{}, nil, map[projectvo.ProjectID]analysisplan.Plan{project.ID(): plan}, project)
	h := loadgavelspace.NewHandler(&fakeFinder{declaration: declaration})
	q, err := loadgavelspace.NewQuery("/path/to/gavel.yaml")
	require.NoError(t, err)

	result, err := h.Execute(context.Background(), q)

	require.NoError(t, err)
	require.Len(t, result.View.Projects[0].Bridges, 1)
	assert.Equal(t, loadgavelspace.BridgeView{
		Name: "shellcheck", Aspect: "//tools/lint:shellcheck.bzl%shellcheck_gavel", SARIFSuffix: ".shellcheck.sarif", BuildFlags: []string{"--flag"},
	}, result.View.Projects[0].Bridges[0])
}

func TestExecute_ViewExposesTheCompleteGateRules(t *testing.T) {
	project, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, "core"), projecttest.Name(t, "core"), projecttest.TargetPattern(t, "//core/..."), projecttest.Moment)
	require.NoError(t, err)
	quality, err := gatepolicy.NewRule("code_quality", gatepolicy.StrategyCountBySeverity,
		gatepolicy.WithThreshold(gatepolicy.ThresholdMaxError, 0),
		gatepolicy.WithThreshold(gatepolicy.ThresholdMaxWarning, 500),
		gatepolicy.WithThreshold(gatepolicy.ThresholdMaxNote, 500),
		gatepolicy.WithMinResolved(2))
	require.NoError(t, err)
	coverage, err := gatepolicy.NewRule("coverage", gatepolicy.StrategyMinPercentage,
		gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 80), gatepolicy.WithMinDelta(-1.5))
	require.NoError(t, err)
	license, err := gatepolicy.NewRule("license", gatepolicy.StrategyForbiddenList, gatepolicy.WithForbidden([]string{"GPL-3.0"}))
	require.NoError(t, err)
	policy, err := gatepolicy.NewPolicy([]gatepolicy.Rule{quality, coverage, license})
	require.NoError(t, err)
	project.EnforceGate(policy, time.Now())
	h := loadgavelspace.NewHandler(&fakeFinder{declaration: declare(t, "test", project)})
	q, err := loadgavelspace.NewQuery("/path/to/gavel.yaml")
	require.NoError(t, err)

	result, err := h.Execute(context.Background(), q)

	require.NoError(t, err)
	rules := result.View.Projects[0].GateRules
	require.Len(t, rules, 3)
	minResolved := 2
	minDelta := -1.5
	assert.Equal(t, loadgavelspace.GateRuleView{
		Subtype: "code_quality", Strategy: "count_by_severity",
		Thresholds:  map[string]float64{"maxError": 0, "maxWarning": 500, "maxNote": 500},
		MinResolved: &minResolved,
	}, rules[0])
	assert.Equal(t, loadgavelspace.GateRuleView{
		Subtype: "coverage", Strategy: "min_percentage",
		Thresholds: map[string]float64{"min": 80}, MinDelta: &minDelta,
	}, rules[1])
	assert.Equal(t, []string{"GPL-3.0"}, rules[2].Forbidden)
}

func TestExecute_ViewExposesTheCoverageOptionsOfThePlan(t *testing.T) {
	core := newCore(t)
	scope, err := analysisplan.NewScope(core.Pattern(), nil)
	require.NoError(t, err)
	options, err := analysisplan.NewCoverageOptions("small,large", "-slow", "//core/...")
	require.NoError(t, err)
	plan, err := analysisplan.NewPlan(scope, nil, nil, options)
	require.NoError(t, err)
	declaration := declareWithPlans(t, "myrepo", gavelspacevo.ServerConfig{}, nil, map[projectvo.ProjectID]analysisplan.Plan{core.ID(): plan}, core)
	q, err := loadgavelspace.NewQuery("/path/to/gavel.yaml")
	require.NoError(t, err)

	result, err := loadgavelspace.NewHandler(&fakeFinder{declaration: declaration}).Execute(context.Background(), q)

	require.NoError(t, err)
	assert.Equal(t, loadgavelspace.CoverageOptionsView{TestSizeFilters: "small,large", TestTagFilters: "-slow", InstrumentationFilter: "//core/..."}, result.View.Projects[0].CoverageOptions)
}

func TestExecute_ViewWithoutCoverageOptionsLeavesThemEmpty(t *testing.T) {
	q, err := loadgavelspace.NewQuery("/path/to/gavel.yaml")
	require.NoError(t, err)

	result, err := loadgavelspace.NewHandler(&fakeFinder{declaration: declare(t, "myrepo", newCore(t))}).Execute(context.Background(), q)

	require.NoError(t, err)
	assert.Equal(t, loadgavelspace.CoverageOptionsView{}, result.View.Projects[0].CoverageOptions)
}
