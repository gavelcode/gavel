package loaddeclaration_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/projecttest"
	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/analysisplan"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/archpolicy"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/declaredproject"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/workspace"
	"github.com/usegavel/gavel/core/workspace/workspacetest"
)

type fakeFinder struct {
	declaration loaddeclaration.Found
	err         error
	workspace   string
	explicit    string
}

func (f *fakeFinder) Load(workspace, explicit string) (loaddeclaration.Found, error) {
	f.workspace, f.explicit = workspace, explicit
	return f.declaration, f.err
}

type fakeRules struct {
	drafts  map[string]loaddeclaration.ProjectDraft
	refused map[string]error
	tenants []string
}

func (f *fakeRules) Preview(tenantID tenant.TenantID, declared declaredproject.Project) (loaddeclaration.ProjectDraft, error) {
	f.tenants = append(f.tenants, tenantID.String())
	if err, refused := f.refused[declared.Name()]; refused {
		return loaddeclaration.ProjectDraft{}, err
	}
	if draft, known := f.drafts[declared.Name()]; known {
		return draft, nil
	}
	return loaddeclaration.ProjectDraft{Key: declared.Key(), DefaultBranch: "main"}, nil
}

type declaredOption func(*declaredSpec)

type declaredSpec struct {
	excludes  []string
	selection map[string][]string
	bridges   []analysisplan.Bridge
	coverage  analysisplan.CoverageOptions
}

func withExcludes(excludes ...string) declaredOption {
	return func(s *declaredSpec) { s.excludes = excludes }
}

func withSelection(selection map[string][]string) declaredOption {
	return func(s *declaredSpec) { s.selection = selection }
}

func withBridges(bridges ...analysisplan.Bridge) declaredOption {
	return func(s *declaredSpec) { s.bridges = bridges }
}

func withCoverage(options analysisplan.CoverageOptions) declaredOption {
	return func(s *declaredSpec) { s.coverage = options }
}

func declared(t *testing.T, name, pattern string, opts ...declaredOption) declaredproject.Project {
	t.Helper()
	spec := declaredSpec{}
	for _, opt := range opts {
		opt(&spec)
	}
	parsed := make([]projectvo.TargetPattern, 0, len(spec.excludes))
	for _, exclude := range spec.excludes {
		parsed = append(parsed, projecttest.TargetPattern(t, exclude))
	}
	scope, err := projectvo.NewScope(projecttest.TargetPattern(t, pattern), parsed)
	require.NoError(t, err)
	plan, err := analysisplan.NewPlan(scope, spec.selection, spec.bridges, spec.coverage)
	require.NoError(t, err)
	project, err := declaredproject.New(name, projecttest.TargetPattern(t, pattern), nil, nil, plan)
	require.NoError(t, err)
	return project
}

func declaration(t *testing.T, name string, projects ...declaredproject.Project) loaddeclaration.Found {
	t.Helper()
	return loaddeclaration.Found{TenantID: tenant.LocalTenantID, Declaration: workspacetest.Declaration(t, name, workspace.Workspace{}, projects...)}
}

func withWorkspace(t *testing.T, found loaddeclaration.Found, server valueobjects.ServerConfig, bazelConfigs []string) loaddeclaration.Found {
	t.Helper()
	declared, err := workspace.New(server, bazelConfigs)
	require.NoError(t, err)
	found.Declaration = workspacetest.Declaration(t, found.Declaration.Name().String(), declared, found.Declaration.Projects().List()...)
	return found
}

func query(t *testing.T, opts ...loaddeclaration.QueryOption) loaddeclaration.Query {
	t.Helper()
	q, err := loaddeclaration.NewQuery("/workspace", opts...)
	require.NoError(t, err)
	return q
}

var knownTools = workspacetest.Tools{
	"go":         {"golangci-lint", "archtest", "dddcheck"},
	"python":     {"ruff"},
	"typescript": {"eslint", "archtest"},
	"common":     {"nocomments"},
}

func handlerOf(finder loaddeclaration.Finder, rules loaddeclaration.ProjectRules, opts ...loaddeclaration.HandlerOption) *loaddeclaration.Handler {
	return loaddeclaration.NewHandler(finder, rules, knownTools, opts...)
}

func TestExecute_ViewCarriesTheGavelspaceAndTheProjects(t *testing.T) {
	d := withWorkspace(t, declaration(t, "myrepo", declared(t, "core", "//core/...")), workspacetest.Server(t, "https://gavel.dev", "tok"), []string{"remote"})
	h := handlerOf(&fakeFinder{declaration: d}, &fakeRules{})

	result, err := h.Execute(context.Background(), query(t))

	require.NoError(t, err)
	assert.Equal(t, "myrepo", result.View.DeclarationName)
	assert.Equal(t, tenant.LocalTenantID.String(), result.View.TenantID)
	assert.Equal(t, "https://gavel.dev", result.View.ServerURL)
	assert.Equal(t, "tok", result.View.ServerToken)
	assert.Equal(t, []string{"remote"}, result.View.BazelConfigs)
	require.Len(t, result.View.Projects, 1)
	assert.Equal(t, "core", result.View.Projects[0].Name)
	assert.Equal(t, "core", result.View.Projects[0].Key)
	assert.Equal(t, "//core/...", result.View.Projects[0].TargetPattern)
	assert.Equal(t, []string{"remote"}, result.View.Projects[0].BazelConfigs)
}

func TestExecute_LoadingDoesNotGiveTheProjectsAnIdentity(t *testing.T) {
	h := handlerOf(&fakeFinder{declaration: declaration(t, "myrepo", declared(t, "core", "//core/..."))}, &fakeRules{})

	result, err := h.Execute(context.Background(), query(t))

	require.NoError(t, err)
	assert.Empty(t, result.View.Projects[0].ID)
}

func TestExecute_ViewTakesWhatTheProjectWouldBeBornWith(t *testing.T) {
	minResolved := 2
	minDelta := -1.5
	rules := &fakeRules{drafts: map[string]loaddeclaration.ProjectDraft{"core": {
		Key:           "core",
		DefaultBranch: "develop",
		Languages:     []string{"go", "java"},
		GateRules: []loaddeclaration.GateRuleView{
			{
				Subtype: "code_quality", Strategy: "count_by_severity",
				Thresholds:  map[string]float64{"maxError": 0, "maxWarning": 500, "maxNote": 500},
				MinResolved: &minResolved,
			},
			{Subtype: "coverage", Strategy: "min_percentage", Thresholds: map[string]float64{"min": 80}, MinDelta: &minDelta},
			{Subtype: "license", Strategy: "forbidden_list", Forbidden: []string{"GPL-3.0"}},
		},
	}}}
	h := handlerOf(&fakeFinder{declaration: declaration(t, "myrepo", declared(t, "core", "//core/..."))}, rules)

	result, err := h.Execute(context.Background(), query(t))

	require.NoError(t, err)
	project := result.View.Projects[0]
	assert.Equal(t, "develop", project.DefaultBranch)
	assert.Equal(t, []string{"go", "java"}, project.Languages)
	require.Len(t, project.GateRules, 3)
	assert.Equal(t, rules.drafts["core"].GateRules, project.GateRules)
}

func TestExecute_AsksTheProjectRulesInTheTenantOfTheGavelspace(t *testing.T) {
	rules := &fakeRules{}
	h := handlerOf(&fakeFinder{declaration: declaration(t, "myrepo", declared(t, "core", "//core/..."), declared(t, "web", "//web/..."))}, rules)

	_, err := h.Execute(context.Background(), query(t))

	require.NoError(t, err)
	assert.Equal(t, []string{tenant.LocalTenantID.String(), tenant.LocalTenantID.String()}, rules.tenants)
}

func TestExecute_ViewWithoutExcludesOrToolingKeepsThemEmpty(t *testing.T) {
	h := handlerOf(&fakeFinder{declaration: declaration(t, "myrepo", declared(t, "core", "//core/..."))}, &fakeRules{})

	result, err := h.Execute(context.Background(), query(t))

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
	project := declared(t, "core", "//core/...", withExcludes("//core/gen/..."), withSelection(map[string][]string{"go": {"golangci-lint"}}))
	h := handlerOf(&fakeFinder{declaration: declaration(t, "myrepo", project)}, &fakeRules{})

	result, err := h.Execute(context.Background(), query(t))

	require.NoError(t, err)
	assert.Equal(t, []string{"//core/gen/..."}, result.View.Projects[0].ExcludePatterns)
	assert.Equal(t, map[string][]string{"go": {"golangci-lint"}}, result.View.Projects[0].ToolSelection)
}

func TestExecute_ViewExposesProjectBridges(t *testing.T) {
	bridge, err := analysisplan.NewBridge("shellcheck", "//tools/lint:shellcheck.bzl%shellcheck_gavel", ".shellcheck.sarif", []string{"--flag"})
	require.NoError(t, err)
	h := handlerOf(&fakeFinder{declaration: declaration(t, "myrepo", declared(t, "core", "//core/...", withBridges(bridge)))}, &fakeRules{})

	result, err := h.Execute(context.Background(), query(t))

	require.NoError(t, err)
	require.Len(t, result.View.Projects[0].Bridges, 1)
	assert.Equal(t, loaddeclaration.BridgeView{
		Name: "shellcheck", Aspect: "//tools/lint:shellcheck.bzl%shellcheck_gavel", SARIFSuffix: ".shellcheck.sarif", BuildFlags: []string{"--flag"},
	}, result.View.Projects[0].Bridges[0])
}

func TestExecute_ViewExposesTheCoverageOptionsOfThePlan(t *testing.T) {
	options, err := analysisplan.NewCoverageOptions("small,large", "-slow", "//core/...")
	require.NoError(t, err)
	h := handlerOf(&fakeFinder{declaration: declaration(t, "myrepo", declared(t, "core", "//core/...", withCoverage(options)))}, &fakeRules{})

	result, err := h.Execute(context.Background(), query(t))

	require.NoError(t, err)
	assert.Equal(t, loaddeclaration.CoverageOptionsView{TestSizeFilters: "small,large", TestTagFilters: "-slow", InstrumentationFilter: "//core/..."}, result.View.Projects[0].CoverageOptions)
}

func TestExecute_ViewWithoutCoverageOptionsLeavesThemEmpty(t *testing.T) {
	h := handlerOf(&fakeFinder{declaration: declaration(t, "myrepo", declared(t, "core", "//core/..."))}, &fakeRules{})

	result, err := h.Execute(context.Background(), query(t))

	require.NoError(t, err)
	assert.Equal(t, loaddeclaration.CoverageOptionsView{}, result.View.Projects[0].CoverageOptions)
}

func TestExecute_FinderError(t *testing.T) {
	h := handlerOf(&fakeFinder{err: fmt.Errorf("file not found")}, &fakeRules{})

	_, err := h.Execute(context.Background(), query(t))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "load workspace: file not found")
}

func TestNewQuery_EmptyWorkspace(t *testing.T) {
	_, err := loaddeclaration.NewQuery("")
	require.ErrorIs(t, err, loaddeclaration.ErrInvalidQuery)
}

type fakeArchLoader struct {
	policy archpolicy.Policy
	err    error
}

func (f *fakeArchLoader) LoadPolicy(_ string) (archpolicy.Policy, error) {
	return f.policy, f.err
}

func TestExecute_AppliesArchPolicyWhenLoaderProvided(t *testing.T) {
	layer, err := archpolicy.NewLayer("domain", []string{"core/domain/"})
	require.NoError(t, err)
	policy, err := archpolicy.NewPolicy([]archpolicy.Layer{layer}, nil, false)
	require.NoError(t, err)
	h := handlerOf(&fakeFinder{declaration: declaration(t, "test", declared(t, "core", "//core/..."))}, &fakeRules{}, loaddeclaration.WithArchPolicyLoader(&fakeArchLoader{policy: policy}))

	result, err := h.Execute(context.Background(), query(t))

	require.NoError(t, err)
	require.NotNil(t, result.View.ArchPolicy)
	require.Len(t, result.View.ArchPolicy.Layers, 1)
	assert.Equal(t, "domain", result.View.ArchPolicy.Layers[0].Name)
	assert.Equal(t, []string{"core/domain/"}, result.View.ArchPolicy.Layers[0].Patterns)
}

func TestExecute_NoArchitectureFileIsNoPolicyAndNoError(t *testing.T) {
	loader := &fakeArchLoader{err: fmt.Errorf("read /w/.gavel/architecture.yml: %w", loaddeclaration.ErrNoArchPolicy)}
	h := handlerOf(&fakeFinder{declaration: declaration(t, "test", declared(t, "core", "//core/..."))}, &fakeRules{}, loaddeclaration.WithArchPolicyLoader(loader))

	result, err := h.Execute(context.Background(), query(t))

	require.NoError(t, err)
	assert.Nil(t, result.View.ArchPolicy)
	assert.Empty(t, result.View.ArchPolicyError)
}

func noArchitectureFile() *fakeArchLoader {
	return &fakeArchLoader{err: fmt.Errorf("read /w/.gavel/architecture.yml: %w", loaddeclaration.ErrNoArchPolicy)}
}

func TestExecute_NoArchitectureFileWhileAProjectSelectsArchtestIsTold(t *testing.T) {
	projects := []declaredproject.Project{
		declared(t, "api", "//api/...", withSelection(map[string][]string{"go": {"golangci-lint", "archtest"}})),
		declared(t, "web", "//web/...", withSelection(map[string][]string{"typescript": {"eslint"}})),
	}
	h := handlerOf(&fakeFinder{declaration: declaration(t, "test", projects...)}, &fakeRules{}, loaddeclaration.WithArchPolicyLoader(noArchitectureFile()))

	result, err := h.Execute(context.Background(), query(t))

	require.NoError(t, err)
	assert.Nil(t, result.View.ArchPolicy)
	assert.Equal(t, `it does not exist, and project "api" selects archtest: write it, or take archtest out of its tooling`, result.View.ArchPolicyError)
}

func TestExecute_NoArchitectureFileNamesEveryProjectThatSelectsArchtest(t *testing.T) {
	archtest := map[string][]string{"go": {"archtest"}}
	projects := []declaredproject.Project{
		declared(t, "a", "//a/...", withSelection(archtest)),
		declared(t, "plain", "//plain/..."),
		declared(t, "b", "//b/...", withSelection(archtest)),
	}
	h := handlerOf(&fakeFinder{declaration: declaration(t, "test", projects...)}, &fakeRules{}, loaddeclaration.WithArchPolicyLoader(noArchitectureFile()))

	result, err := h.Execute(context.Background(), query(t))

	require.NoError(t, err)
	assert.Equal(t, `it does not exist, and projects "a", "b" select archtest: write it, or take archtest out of their tooling`, result.View.ArchPolicyError)
}

func TestExecute_NoArchitectureFileNamesTheToolsThatNeedIt(t *testing.T) {
	one := map[string][]string{"go": {"golangci-lint", "dddcheck"}}
	both := map[string][]string{"go": {"archtest", "dddcheck"}}
	single := handlerOf(&fakeFinder{declaration: declaration(t, "test", declared(t, "api", "//api/...", withSelection(one)))}, &fakeRules{}, loaddeclaration.WithArchPolicyLoader(noArchitectureFile()))
	several := handlerOf(&fakeFinder{declaration: declaration(t, "test",
		declared(t, "a", "//a/...", withSelection(map[string][]string{"go": {"archtest"}})),
		declared(t, "b", "//b/...", withSelection(one)))}, &fakeRules{}, loaddeclaration.WithArchPolicyLoader(noArchitectureFile()))
	twoTools := handlerOf(&fakeFinder{declaration: declaration(t, "test", declared(t, "api", "//api/...", withSelection(both)))}, &fakeRules{}, loaddeclaration.WithArchPolicyLoader(noArchitectureFile()))

	one1, err := single.Execute(context.Background(), query(t))
	require.NoError(t, err)
	two, err := twoTools.Execute(context.Background(), query(t))
	require.NoError(t, err)
	many, err := several.Execute(context.Background(), query(t))
	require.NoError(t, err)

	assert.Equal(t, `it does not exist, and project "api" selects dddcheck: write it, or take dddcheck out of its tooling`, one1.View.ArchPolicyError)
	assert.Equal(t, `it does not exist, and project "api" selects archtest and dddcheck: write it, or take archtest and dddcheck out of its tooling`, two.View.ArchPolicyError)
	assert.Equal(t, `it does not exist, and projects "a", "b" select archtest and dddcheck: write it, or take archtest and dddcheck out of their tooling`, many.View.ArchPolicyError)
}

func TestExecute_NoArchitectureFileOnlyMattersForTheProjectsTheQueryKeeps(t *testing.T) {
	archtest := map[string][]string{"go": {"archtest"}}
	projects := []declaredproject.Project{
		declared(t, "api", "//api/...", withSelection(archtest)),
		declared(t, "web", "//web/..."),
	}
	h := handlerOf(&fakeFinder{declaration: declaration(t, "test", projects...)}, &fakeRules{}, loaddeclaration.WithArchPolicyLoader(noArchitectureFile()))

	kept, err := h.Execute(context.Background(), query(t, loaddeclaration.WithProjectFilter("web")))
	dropped, errDropped := h.Execute(context.Background(), query(t, loaddeclaration.WithProjectFilter("api")))

	require.NoError(t, err)
	require.NoError(t, errDropped)
	assert.Empty(t, kept.View.ArchPolicyError)
	assert.Equal(t, `it does not exist, and project "api" selects archtest: write it, or take archtest out of its tooling`, dropped.View.ArchPolicyError)
}

func TestExecute_ALibraryLayerIsMarkedInTheView(t *testing.T) {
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
	h := handlerOf(&fakeFinder{declaration: declaration(t, "test", declared(t, "core", "//core/..."))}, &fakeRules{}, loaddeclaration.WithArchPolicyLoader(&fakeArchLoader{policy: applied}))

	result, err := h.Execute(context.Background(), query(t))

	require.NoError(t, err)
	layers := result.View.ArchPolicy.Layers
	require.Len(t, layers, 2)
	assert.False(t, layers[0].Library)
	assert.True(t, layers[1].Library)
}

func TestExecute_AnArchitectureFileThatCannotBeReadIsTold(t *testing.T) {
	loader := &fakeArchLoader{err: fmt.Errorf("parse architecture config: rule domain-purity: unknown layer %q", "domein")}
	h := handlerOf(&fakeFinder{declaration: declaration(t, "test", declared(t, "core", "//core/..."))}, &fakeRules{}, loaddeclaration.WithArchPolicyLoader(loader))

	result, err := h.Execute(context.Background(), query(t))

	require.NoError(t, err)
	assert.Nil(t, result.View.ArchPolicy)
	assert.Contains(t, result.View.ArchPolicyError, `unknown layer "domein"`)
}

func TestExecute_ResultSaysWhichConfigWasRead(t *testing.T) {
	d := declaration(t, "test", declared(t, "core", "//core/..."))
	d.ConfigPath = "/workspace/.gavel/gavel.yaml"
	h := handlerOf(&fakeFinder{declaration: d}, &fakeRules{})

	result, err := h.Execute(context.Background(), query(t))

	require.NoError(t, err)
	assert.Equal(t, "/workspace/.gavel/gavel.yaml", result.ConfigPath)
}

func TestExecute_PassesTheWorkspaceAndTheExplicitPathToTheFinder(t *testing.T) {
	finder := &fakeFinder{declaration: declaration(t, "test", declared(t, "core", "//core/..."))}
	h := handlerOf(finder, &fakeRules{})

	_, err := h.Execute(context.Background(), query(t, loaddeclaration.WithConfigPath("/elsewhere.yaml")))

	require.NoError(t, err)
	assert.Equal(t, "/workspace", finder.workspace)
	assert.Equal(t, "/elsewhere.yaml", finder.explicit)
}

func TestExecute_FiltersProjectByName(t *testing.T) {
	d := declaration(t, "test", declared(t, "core", "//core/..."), declared(t, "web", "//web/..."))
	h := handlerOf(&fakeFinder{declaration: d}, &fakeRules{})

	result, err := h.Execute(context.Background(), query(t, loaddeclaration.WithProjectFilter("web")))

	require.NoError(t, err)
	require.Len(t, result.View.Projects, 1)
	assert.Equal(t, "web", result.View.Projects[0].Name)
	require.Len(t, result.Declaration.Projects().List(), 1)
	assert.Equal(t, "web", result.Declaration.Projects().List()[0].Name())
}

func TestExecute_WithoutFilterDeclaresEveryProjectInTheOrderOfTheFile(t *testing.T) {
	d := declaration(t, "test", declared(t, "core", "//core/..."), declared(t, "web", "//web/..."))
	h := handlerOf(&fakeFinder{declaration: d}, &fakeRules{})

	result, err := h.Execute(context.Background(), query(t))

	require.NoError(t, err)
	require.Len(t, result.Declaration.Projects().List(), 2)
	assert.Equal(t, "core", result.Declaration.Projects().List()[0].Name())
	assert.Equal(t, "web", result.Declaration.Projects().List()[1].Name())
	assert.Equal(t, "core", result.View.Projects[0].Name)
	assert.Equal(t, "web", result.View.Projects[1].Name)
}

func TestExecute_FilterNotFoundReturnsError(t *testing.T) {
	h := handlerOf(&fakeFinder{declaration: declaration(t, "test", declared(t, "core", "//core/..."), declared(t, "web", "//web/..."))}, &fakeRules{})

	_, err := h.Execute(context.Background(), query(t, loaddeclaration.WithProjectFilter("nonexistent")))

	require.ErrorIs(t, err, loaddeclaration.ErrInvalidQuery)
	assert.Contains(t, err.Error(), `project "nonexistent" is not declared`)
	assert.Contains(t, err.Error(), "the declared projects are: core, web")
}

func TestExecute_AProjectTheProjectRulesRefuseIsAnErrorOfTheFile(t *testing.T) {
	rules := &fakeRules{refused: map[string]error{"web": errors.New("gate: boom")}}
	d := declaration(t, "test", declared(t, "core", "//core/..."), declared(t, "web", "//web/..."))
	h := handlerOf(&fakeFinder{declaration: d}, rules)

	_, err := h.Execute(context.Background(), query(t))

	require.Error(t, err)
	require.ErrorIs(t, err, loaddeclaration.ErrInvalidDeclaration)
	assert.EqualError(t, err, `load workspace: parse gavel config: projects[1] "web": gate: boom`)
}

func TestExecute_AProjectTheProjectRulesRefuseIsRefusedEvenWhenAnotherOneIsFiltered(t *testing.T) {
	rules := &fakeRules{refused: map[string]error{"web": errors.New("gate: boom")}}
	d := declaration(t, "test", declared(t, "core", "//core/..."), declared(t, "web", "//web/..."))
	h := handlerOf(&fakeFinder{declaration: d}, rules)

	_, err := h.Execute(context.Background(), query(t, loaddeclaration.WithProjectFilter("core")))

	require.Error(t, err)
	require.ErrorIs(t, err, loaddeclaration.ErrInvalidDeclaration)
	assert.Contains(t, err.Error(), `projects[1] "web"`)
}

func TestExecute_AFaultOfTheWholeFileIsSaidOnceWithoutBlamingAProject(t *testing.T) {
	fault := loaddeclaration.NewFileError("default_branch", errors.New("branch must not be empty"))
	rules := &fakeRules{refused: map[string]error{"core": fault, "web": fault}}
	d := declaration(t, "test", declared(t, "core", "//core/..."), declared(t, "web", "//web/..."))
	h := handlerOf(&fakeFinder{declaration: d}, rules)

	_, err := h.Execute(context.Background(), query(t))

	require.ErrorIs(t, err, loaddeclaration.ErrInvalidDeclaration)
	assert.EqualError(t, err, "load workspace: parse gavel config: default_branch: branch must not be empty")
}

func TestExecute_AProjectTheProjectRulesRefuseNamesTheFileItCameFrom(t *testing.T) {
	rules := &fakeRules{refused: map[string]error{"web": errors.New("gate: boom")}}
	d := declaration(t, "test", declared(t, "web", "//web/..."))
	d.ConfigPath = "/repo/.gavel/gavel.yaml"
	h := handlerOf(&fakeFinder{declaration: d}, rules)

	_, err := h.Execute(context.Background(), query(t))

	var fault *loaddeclaration.DeclarationError
	require.ErrorAs(t, err, &fault)
	assert.Equal(t, "/repo/.gavel/gavel.yaml", fault.Path())
	assert.EqualError(t, err, `load workspace: parse gavel config: projects[0] "web": gate: boom`)
}

func TestDeclarationErrorSaysTheSameAsItsCauseAndKeepsIt(t *testing.T) {
	cause := errors.New("boom")

	fault := loaddeclaration.NewDeclarationError("/repo/gavel.yaml", cause)

	require.ErrorIs(t, fault, cause)
	assert.Equal(t, "boom", fault.Error())
	assert.Equal(t, "/repo/gavel.yaml", fault.Path())
}

func TestFileErrorKeepsItsCause(t *testing.T) {
	cause := errors.New("boom")

	fault := loaddeclaration.NewFileError("default_branch", cause)

	require.ErrorIs(t, fault, cause)
	assert.Equal(t, "default_branch", fault.Section())
}

func TestNewHandlerPanicsOnNilCollaborators(t *testing.T) {
	assert.Panics(t, func() { loaddeclaration.NewHandler(nil, &fakeRules{}, knownTools) })
	assert.Panics(t, func() { loaddeclaration.NewHandler(&fakeFinder{}, nil, knownTools) })
	assert.Panics(t, func() { loaddeclaration.NewHandler(&fakeFinder{}, &fakeRules{}, nil) })
}

func TestExecute_WithLoggerOption(t *testing.T) {
	h := handlerOf(&fakeFinder{declaration: declaration(t, "test", declared(t, "core", "//core/..."))}, &fakeRules{}, loaddeclaration.WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))))

	result, err := h.Execute(context.Background(), query(t))

	require.NoError(t, err)
	assert.Len(t, result.View.Projects, 1)
}

func TestExecute_AnArchitectureFileThatCannotBeUsedIsReportedInTheResultNotAtWarningLevel(t *testing.T) {
	var logged bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelInfo}))
	loader := &fakeArchLoader{err: errors.New("layers that match no folder of the repository: domain (x/...)")}
	h := handlerOf(&fakeFinder{declaration: declaration(t, "test", declared(t, "core", "//core/..."))}, &fakeRules{}, loaddeclaration.WithArchPolicyLoader(loader), loaddeclaration.WithLogger(logger))

	result, err := h.Execute(context.Background(), query(t))

	require.NoError(t, err)
	assert.Contains(t, result.View.ArchPolicyError, "match no folder")
	assert.Empty(t, logged.String())
}

func serverView(t *testing.T, declaredURL, declaredToken string, opts ...loaddeclaration.QueryOption) (loaddeclaration.WorkspaceView, error) {
	t.Helper()
	d := withWorkspace(t, declaration(t, "myrepo", declared(t, "core", "//core/...")), workspacetest.Server(t, declaredURL, declaredToken), nil)
	result, err := handlerOf(&fakeFinder{declaration: d}, &fakeRules{}).Execute(context.Background(), query(t, opts...))
	if err != nil {
		return loaddeclaration.WorkspaceView{}, fmt.Errorf("execute: %w", err)
	}
	return result.View, nil
}

func TestExecute_WithoutAServerGivenTheViewKeepsTheDeclaredOne(t *testing.T) {
	view, err := serverView(t, "https://gavel.dev", "file-token", loaddeclaration.WithServer("", ""))

	require.NoError(t, err)
	assert.Equal(t, "https://gavel.dev", view.ServerURL)
	assert.Equal(t, "file-token", view.ServerToken)
}

func TestExecute_ATokenGivenGoesWithTheDeclaredServer(t *testing.T) {
	view, err := serverView(t, "https://gavel.dev", "", loaddeclaration.WithServer("", "hand-token"))

	require.NoError(t, err)
	assert.Equal(t, "https://gavel.dev", view.ServerURL)
	assert.Equal(t, "hand-token", view.ServerToken)
}

func TestExecute_ATokenGivenWinsOverTheDeclaredOne(t *testing.T) {
	view, err := serverView(t, "https://gavel.dev", "file-token", loaddeclaration.WithServer("", "hand-token"))

	require.NoError(t, err)
	assert.Equal(t, "hand-token", view.ServerToken)
}

func TestExecute_TheSameServerGivenKeepsTheDeclaredToken(t *testing.T) {
	view, err := serverView(t, "https://gavel.dev", "file-token", loaddeclaration.WithServer("https://gavel.dev/", ""))

	require.NoError(t, err)
	assert.Equal(t, "file-token", view.ServerToken)
}

func TestExecute_AnotherServerGivenNeverGetsTheDeclaredToken(t *testing.T) {
	view, err := serverView(t, "https://gavel.dev", "file-token", loaddeclaration.WithServer("https://other.dev", ""))

	require.NoError(t, err)
	assert.Equal(t, "https://other.dev", view.ServerURL)
	assert.Empty(t, view.ServerToken)
}

func TestExecute_ATokenGivenWithoutAnyServerLeavesTheViewWithoutOne(t *testing.T) {
	view, err := serverView(t, "", "", loaddeclaration.WithServer("", "hand-token"))

	require.NoError(t, err)
	assert.Empty(t, view.ServerURL)
	assert.Empty(t, view.ServerToken)
}

func TestExecute_AServerGivenThatIsNotAnAddressIsNotAFaultOfTheFile(t *testing.T) {
	_, err := serverView(t, "https://gavel.dev", "file-token", loaddeclaration.WithServer("localhost:8080", "hand-token"))

	require.ErrorIs(t, err, valueobjects.ErrInvalidServer)
	require.NotErrorIs(t, err, loaddeclaration.ErrInvalidDeclaration)
	var fault *loaddeclaration.DeclarationError
	require.NotErrorAs(t, err, &fault)
	require.EqualError(t, err, `execute: load workspace: --server: invalid server: the address "localhost:8080" must start with http:// or https://`)
	assert.NotContains(t, err.Error(), "hand-token")
	assert.NotContains(t, err.Error(), "file-token")
}

func TestExecute_RefusesAToolTheCatalogDoesNotKnow(t *testing.T) {
	cases := map[string]struct {
		selection map[string][]string
		message   string
	}{
		"a misspelled tool":                 {map[string][]string{"go": {"golangci-lnt"}}, `tooling: language "go": unknown tool "golangci-lnt" (known: golangci-lint, archtest, dddcheck)`},
		"a tool of another language":        {map[string][]string{"go": {"golangci-lint", "ruff"}}, `tooling: language "go": unknown tool "ruff" (known: golangci-lint, archtest, dddcheck)`},
		"a common tool that does not exist": {map[string][]string{"common": {"nocommnts"}}, `tooling: language "common": unknown tool "nocommnts" (known: nocomments)`},
		"a language without tools":          {map[string][]string{"kotlin": {"detekt"}}, `tooling: language "kotlin": unknown tool "detekt" (no tools are known for this language)`},
		"a language written in uppercase":   {map[string][]string{"Go": {"golangci-lint"}}, `tooling: language "Go": unknown tool "golangci-lint" (languages are written in lowercase: "go")`},
	}
	for name, scenario := range cases {
		t.Run(name, func(t *testing.T) {
			found := declaration(t, "test", declared(t, "core", "//core/..."), declared(t, "backend", "//backend/...", withSelection(scenario.selection)))
			h := handlerOf(&fakeFinder{declaration: found}, &fakeRules{})

			_, err := h.Execute(context.Background(), query(t))

			require.ErrorIs(t, err, loaddeclaration.ErrInvalidDeclaration)
			assert.Equal(t, `load workspace: parse gavel config: projects[1] "backend": `+scenario.message, err.Error())
		})
	}
}

func TestExecute_AcceptsTheToolsTheCatalogKnows(t *testing.T) {
	found := declaration(t, "test", declared(t, "core", "//core/...", withSelection(map[string][]string{"go": {"golangci-lint", "archtest"}, "common": {"nocomments"}})))
	h := handlerOf(&fakeFinder{declaration: found}, &fakeRules{})

	_, err := h.Execute(context.Background(), query(t))

	require.NoError(t, err)
}

func TestExecute_LeavesToTheProjectContextALanguageItRefuses(t *testing.T) {
	found := declaration(t, "test", declared(t, "core", "//core/...", withSelection(map[string][]string{"  ": {"x"}})))
	h := handlerOf(&fakeFinder{declaration: found}, &fakeRules{})

	_, err := h.Execute(context.Background(), query(t))

	require.NoError(t, err)
}

func TestExecute_NoArchitectureFileStopsOnlyTheProjectsThatSelectTheToolsThatReadIt(t *testing.T) {
	archtest := map[string][]string{"go": {"archtest"}}
	projects := []declaredproject.Project{
		declared(t, "a", "//a/...", withSelection(archtest)),
		declared(t, "plain", "//plain/..."),
		declared(t, "b", "//b/...", withSelection(archtest)),
	}
	h := handlerOf(&fakeFinder{declaration: declaration(t, "test", projects...)}, &fakeRules{}, loaddeclaration.WithArchPolicyLoader(noArchitectureFile()))

	result, err := h.Execute(context.Background(), query(t))

	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b"}, result.View.UnjudgeableProjects)
}

func TestExecute_NoArchitectureFileStopsNobodyWhenTheProjectAskedForDoesNotNeedIt(t *testing.T) {
	archtest := map[string][]string{"go": {"archtest"}}
	projects := []declaredproject.Project{
		declared(t, "a", "//a/...", withSelection(archtest)),
		declared(t, "plain", "//plain/..."),
	}
	h := handlerOf(&fakeFinder{declaration: declaration(t, "test", projects...)}, &fakeRules{}, loaddeclaration.WithArchPolicyLoader(noArchitectureFile()))
	asked := query(t, loaddeclaration.WithProjectFilter("plain"))

	result, err := h.Execute(context.Background(), asked)

	require.NoError(t, err)
	assert.Empty(t, result.View.UnjudgeableProjects)
	assert.Empty(t, result.View.ArchPolicyError)
}

func TestExecute_AnArchitectureFileThatCannotBeReadStopsEveryProject(t *testing.T) {
	loader := &fakeArchLoader{err: fmt.Errorf("parse architecture config: unknown layer %q", "domein")}
	projects := []declaredproject.Project{
		declared(t, "a", "//a/...", withSelection(map[string][]string{"go": {"archtest"}})),
		declared(t, "plain", "//plain/..."),
	}
	h := handlerOf(&fakeFinder{declaration: declaration(t, "test", projects...)}, &fakeRules{}, loaddeclaration.WithArchPolicyLoader(loader))

	result, err := h.Execute(context.Background(), query(t))

	require.NoError(t, err)
	assert.Equal(t, []string{"a", "plain"}, result.View.UnjudgeableProjects)
}

func TestExecute_AUsableArchitectureFileStopsNobody(t *testing.T) {
	layer, err := archpolicy.NewLayer("domain", []string{"core/domain/"})
	require.NoError(t, err)
	policy, err := archpolicy.NewPolicy([]archpolicy.Layer{layer}, nil, false)
	require.NoError(t, err)
	loader := &fakeArchLoader{policy: policy}
	h := handlerOf(&fakeFinder{declaration: declaration(t, "test", declared(t, "a", "//a/..."))}, &fakeRules{}, loaddeclaration.WithArchPolicyLoader(loader))

	result, err := h.Execute(context.Background(), query(t))

	require.NoError(t, err)
	assert.Empty(t, result.View.UnjudgeableProjects)
}

func TestExecute_SaysWhichRunsAnUnusableArchitectureStops(t *testing.T) {
	archtest := map[string][]string{"go": {"archtest"}}
	cases := []struct {
		name     string
		projects []declaredproject.Project
		filter   string
		want     string
	}{
		{"some", []declaredproject.Project{declared(t, "a", "//a/...", withSelection(archtest)), declared(t, "plain", "//plain/..."), declared(t, "b", "//b/...", withSelection(archtest))}, "",
			"gavel judge does not run for a, b until it is fixed, nor without --project; the other projects can be judged one at a time with --project"},
		{"all", []declaredproject.Project{declared(t, "a", "//a/...", withSelection(archtest))}, "",
			"gavel judge does not run for any project until it is fixed"},
	}
	for _, scenario := range cases {
		t.Run(scenario.name, func(t *testing.T) {
			h := handlerOf(&fakeFinder{declaration: declaration(t, "test", scenario.projects...)}, &fakeRules{}, loaddeclaration.WithArchPolicyLoader(noArchitectureFile()))

			result, err := h.Execute(context.Background(), query(t))

			require.NoError(t, err)
			assert.Equal(t, scenario.want, result.View.ArchPolicyStops)
		})
	}
}

func TestExecute_AnArchitectureThatCanBeUsedStopsNothing(t *testing.T) {
	h := handlerOf(&fakeFinder{declaration: declaration(t, "test", declared(t, "a", "//a/..."))}, &fakeRules{}, loaddeclaration.WithArchPolicyLoader(noArchitectureFile()))

	result, err := h.Execute(context.Background(), query(t))

	require.NoError(t, err)
	assert.Empty(t, result.View.ArchPolicyStops)
}

func TestNewQuery_RefusesAConfigPathGivenEmpty(t *testing.T) {
	for _, path := range []string{"", "  "} {
		_, err := loaddeclaration.NewQuery("/repo", loaddeclaration.WithGivenConfigPath(path))

		require.ErrorIs(t, err, loaddeclaration.ErrInvalidQuery)
		assert.Contains(t, err.Error(), "config")
	}
}

func TestNewQuery_AConfigPathGivenIsCarried(t *testing.T) {
	query, err := loaddeclaration.NewQuery("/repo", loaddeclaration.WithGivenConfigPath("ci/gavel.yaml"))

	require.NoError(t, err)
	assert.Equal(t, "ci/gavel.yaml", query.ConfigPath())
}

func TestGateRuleView_PublishesTheThresholdsUnderTheNamesTheVocabularyGivesThem(t *testing.T) {
	view := loaddeclaration.GateRuleView{Thresholds: map[string]float64{"maxError": 0, "maxWarning": 10, "min": 80.5}}

	assert.Equal(t, map[string]float64{"max_error": 0, "max_warning": 10, "min": 80.5}, view.PublishedThresholds())
	assert.Nil(t, loaddeclaration.GateRuleView{}.PublishedThresholds())
}
