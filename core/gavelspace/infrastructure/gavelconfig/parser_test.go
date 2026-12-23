package gavelconfig_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/bazelbuild/rules_go/go/runfiles"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/analysisplan"
	"github.com/usegavel/gavel/core/gavelspace/infrastructure/gavelconfig"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	"github.com/usegavel/gavel/core/shared/domain/failure"
)

func locateGavelYaml(t *testing.T) string {
	t.Helper()
	if path, err := runfiles.Rlocation("_main/.gavel/gavel.yaml"); err == nil {
		return path
	}
	dir, err := os.Getwd()
	require.NoError(t, err)
	for {
		candidate := filepath.Join(dir, ".gavel", "gavel.yaml")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal(".gavel/gavel.yaml not found in runfiles or any ancestor directory")
		}
		dir = parent
	}
}

func TestParseGavelProjectYaml(t *testing.T) {
	path := locateGavelYaml(t)

	config, err := gavelconfig.ParseFile(path)
	require.NoError(t, err)

	gs := config.Gavelspace()
	assert.Equal(t, "gavel", gs.ID().String())

	projects := config.Projects()
	require.Len(t, projects, 5, "gavel-project's gavel.yaml must declare 5 projects: core, cli, server, web, tools")

	expected := map[string]string{
		"core":   "//core/...",
		"cli":    "//apps/cli/...",
		"server": "//apps/server/...",
		"web":    "//apps/web/...",
		"tools":  "//tools/...",
	}
	for _, p := range projects {
		pattern, ok := expected[p.Name()]
		assert.True(t, ok, "unexpected project %q in gavel.yaml", p.Name())
		assert.Equal(t, pattern, p.Pattern().String(), "target pattern for project %q", p.Name())
	}
}

func TestParseShouldProduceGavelspaceWithProjects(t *testing.T) {
	data := []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: //backend/...
    tooling: {java: [pmd], kotlin: [spotbugs]}
  - name: frontend
    pattern: //web/...
    tooling: {typescript: [eslint]}
`)

	config, err := gavelconfig.Parse(data)
	require.NoError(t, err)

	gs := config.Gavelspace()
	assert.Equal(t, "my-monorepo", gs.ID().String())
	assert.Len(t, gs.Projects(), 2)
	assert.Len(t, config.Projects(), 2)

	backend := config.Projects()[0]
	assert.Equal(t, "backend", backend.Name())
	assert.Equal(t, "//backend/...", backend.Pattern().String())
	assert.Len(t, backend.Languages(), 2)
	assert.Equal(t, "java", backend.Languages()[0].String())
	assert.Equal(t, "kotlin", backend.Languages()[1].String())
	assert.Equal(t, map[string][]string{"java": {"pmd"}, "kotlin": {"spotbugs"}}, planOf(t, config, backend).Selection())

	frontend := config.Projects()[1]
	assert.Equal(t, "frontend", frontend.Name())
	assert.Equal(t, "//web/...", frontend.Pattern().String())
	assert.Len(t, frontend.Languages(), 1)
	assert.Equal(t, "typescript", frontend.Languages()[0].String())
}

func TestParseShouldKeepCommonToolsInTheSelectionButOutOfTheLanguages(t *testing.T) {
	data := []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: //backend/...
    tooling: {common: [nocomments], go: [golangci-lint]}
`)

	config, err := gavelconfig.Parse(data)
	require.NoError(t, err)

	backend := config.Projects()[0]
	require.Len(t, backend.Languages(), 1)
	assert.Equal(t, "go", backend.Languages()[0].String())
	assert.Equal(t, map[string][]string{"common": {"nocomments"}, "go": {"golangci-lint"}}, planOf(t, config, backend).Selection())
}

func TestParseShouldKeepAProjectWithOnlyCommonToolsSelected(t *testing.T) {
	data := []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: //backend/...
    tooling: {common: [nocomments]}
`)

	config, err := gavelconfig.Parse(data)
	require.NoError(t, err)

	backend := config.Projects()[0]
	assert.Empty(t, backend.Languages())
	assert.Equal(t, map[string][]string{"common": {"nocomments"}}, planOf(t, config, backend).Selection())
}

func TestParseShouldRejectCommonWithNoTools(t *testing.T) {
	data := []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: //backend/...
    tooling: {common: []}
`)

	_, err := gavelconfig.Parse(data)

	require.Error(t, err)
}

func TestParseShouldProduceProjectWithExcludePatterns(t *testing.T) {
	data := []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: //backend/...
    exclude:
      - //backend/gen/...
    tooling: {go: [golangci-lint]}
`)

	config, err := gavelconfig.Parse(data)
	require.NoError(t, err)

	backend := config.Projects()[0]
	assert.Equal(t, []string{"//backend/gen/..."}, excludesOf(planOf(t, config, backend)))
}

func TestParseShouldRejectExcludeOutsideProjectScope(t *testing.T) {
	data := []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: //backend/...
    exclude:
      - //web/...
    tooling: {go: [golangci-lint]}
`)

	_, err := gavelconfig.Parse(data)

	require.Error(t, err)
}

func TestParseShouldProduceQualityGateWithZeroTolerance(t *testing.T) {
	data := []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: //backend/...
    quality_gate:
      findings: {}
`)

	config, err := gavelconfig.Parse(data)
	require.NoError(t, err)

	qg := config.Projects()[0].GatePolicy()
	rules := qg.Rules()
	require.Len(t, rules, 1)

	rule := rules[0]
	assert.Equal(t, evidence.SubtypeCodeQuality.String(), rule.Subtype())
	assert.Equal(t, gatepolicy.StrategyZeroTolerance, rule.Strategy())
}

func TestParseShouldProduceQualityGateWithCountBySeverity(t *testing.T) {
	data := []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: //backend/...
    quality_gate:
      findings:
        max_error: 0
        max_warning: 10
        max_note: 50
`)

	config, err := gavelconfig.Parse(data)
	require.NoError(t, err)

	qg := config.Projects()[0].GatePolicy()
	rules := qg.Rules()
	require.Len(t, rules, 1)

	rule := rules[0]
	assert.Equal(t, evidence.SubtypeCodeQuality.String(), rule.Subtype())
	assert.Equal(t, gatepolicy.StrategyCountBySeverity, rule.Strategy())
}

func TestParseShouldProduceQualityGateWithMinCoverage(t *testing.T) {
	data := []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: //backend/...
    quality_gate:
      coverage:
        min: 80
`)

	config, err := gavelconfig.Parse(data)
	require.NoError(t, err)

	qg := config.Projects()[0].GatePolicy()
	rules := qg.Rules()
	require.Len(t, rules, 1)

	rule := rules[0]
	assert.Equal(t, evidence.SubtypeCoverage.String(), rule.Subtype())
	assert.Equal(t, gatepolicy.StrategyMinPercentage, rule.Strategy())
}

func TestParseShouldProduceQualityGateWithAllRules(t *testing.T) {
	data := []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: //backend/...
    quality_gate:
      findings:
        max_error: 0
      coverage:
        min: 80
      new_code_coverage:
        min: 80
      architecture_violations:
        max: 0
`)

	config, err := gavelconfig.Parse(data)
	require.NoError(t, err)

	qg := config.Projects()[0].GatePolicy()
	assert.Len(t, qg.Rules(), 4)
}

func TestParseShouldProduceQualityGateWithMaxViolations(t *testing.T) {
	data := []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: //backend/...
    quality_gate:
      architecture_violations:
        max: 0
`)

	config, err := gavelconfig.Parse(data)
	require.NoError(t, err)

	qg := config.Projects()[0].GatePolicy()
	rules := qg.Rules()
	require.Len(t, rules, 1)

	rule := rules[0]
	assert.Equal(t, evidence.SubtypeArchitecture.String(), rule.Subtype())
	assert.Equal(t, gatepolicy.StrategyMaxViolations, rule.Strategy())
}

func TestParseShouldProduceQualityGateWithForbiddenLicenseList(t *testing.T) {
	data := []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: //backend/...
    quality_gate:
      license:
        forbidden:
          - GPL-3.0
          - AGPL-3.0
`)

	config, err := gavelconfig.Parse(data)
	require.NoError(t, err)

	qg := config.Projects()[0].GatePolicy()
	rules := qg.Rules()
	require.Len(t, rules, 1)

	rule := rules[0]
	assert.Equal(t, evidence.SubtypeLicense.String(), rule.Subtype())
	assert.Equal(t, gatepolicy.StrategyForbiddenList, rule.Strategy())
	assert.ElementsMatch(t, []string{"GPL-3.0", "AGPL-3.0"}, rule.Forbidden())
}

func TestParseShouldRejectLicenseRuleWithEmptyForbiddenList(t *testing.T) {
	data := []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: //backend/...
    quality_gate:
      license:
        forbidden: []
`)

	_, err := gavelconfig.Parse(data)
	assert.Error(t, err, "license rule with empty forbidden list must be rejected")
}

func TestParseShouldProduceFindingsRuleWithMinResolved(t *testing.T) {
	data := []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: //backend/...
    quality_gate:
      findings:
        max_error: 0
        min_resolved: 5
`)

	config, err := gavelconfig.Parse(data)
	require.NoError(t, err)

	qg := config.Projects()[0].GatePolicy()
	rules := qg.Rules()
	require.Len(t, rules, 1)

	rule := rules[0]
	require.NotNil(t, rule.MinResolved())
	assert.Equal(t, 5, *rule.MinResolved())
}

func TestParseShouldProduceViolationsRuleWithMinResolved(t *testing.T) {
	data := []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: //backend/...
    quality_gate:
      architecture_violations:
        max: 0
        min_resolved: 3
`)

	config, err := gavelconfig.Parse(data)
	require.NoError(t, err)

	qg := config.Projects()[0].GatePolicy()
	rules := qg.Rules()
	require.Len(t, rules, 1)

	rule := rules[0]
	require.NotNil(t, rule.MinResolved())
	assert.Equal(t, 3, *rule.MinResolved())
}

func TestParseShouldProduceCoverageRuleWithMinDelta(t *testing.T) {
	data := []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: //backend/...
    quality_gate:
      coverage:
        min: 80
        min_delta: 0
`)

	config, err := gavelconfig.Parse(data)
	require.NoError(t, err)

	qg := config.Projects()[0].GatePolicy()
	rules := qg.Rules()
	require.Len(t, rules, 1)

	rule := rules[0]
	require.NotNil(t, rule.MinDelta())
	assert.InDelta(t, 0.0, *rule.MinDelta(), 0.001)
}

func TestParseShouldRejectNegativeMinResolved(t *testing.T) {
	data := []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: //backend/...
    quality_gate:
      findings:
        max_error: 0
        min_resolved: -1
`)

	_, err := gavelconfig.Parse(data)
	assert.Error(t, err)
}

func TestParseShouldOmitDeltaFieldsWhenNotSpecified(t *testing.T) {
	data := []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: //backend/...
    quality_gate:
      findings:
        max_error: 0
      coverage:
        min: 80
`)

	config, err := gavelconfig.Parse(data)
	require.NoError(t, err)

	qg := config.Projects()[0].GatePolicy()
	rules := qg.Rules()
	require.Len(t, rules, 2)

	for _, rule := range rules {
		assert.Nil(t, rule.MinResolved(), "no min_resolved specified for %s", rule.Subtype())
		assert.Nil(t, rule.MinDelta(), "no min_delta specified for %s", rule.Subtype())
	}
}

func TestParseShouldRejectNegativeMaxViolations(t *testing.T) {
	data := []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: //backend/...
    quality_gate:
      architecture_violations:
        max: -1
`)

	_, err := gavelconfig.Parse(data)
	assert.Error(t, err)
}

func TestParseShouldProduceServerConfig(t *testing.T) {
	data := []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: //backend/...
server:
  url: https://gavel.example.com
  token: gav_xxx
`)

	config, err := gavelconfig.Parse(data)
	require.NoError(t, err)

	assert.Equal(t, "https://gavel.example.com", config.Workspace().Server().URL())
	assert.Equal(t, "gav_xxx", config.Workspace().Server().Token())
	assert.True(t, config.Workspace().Server().IsConfigured())
}

func TestParseShouldAcceptConfigWithoutServer(t *testing.T) {
	data := []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: //backend/...
`)

	config, err := gavelconfig.Parse(data)
	require.NoError(t, err)

	assert.False(t, config.Workspace().Server().IsConfigured())
}

func TestParseShouldAcceptConfigWithoutQualityGate(t *testing.T) {
	data := []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: //backend/...
`)

	config, err := gavelconfig.Parse(data)
	require.NoError(t, err)

	qg := config.Projects()[0].GatePolicy()
	assert.Empty(t, qg.Rules())
}

func TestParseShouldRejectEmptyName(t *testing.T) {
	data := []byte(`
name: ""
projects:
  - name: backend
    pattern: //backend/...
`)

	_, err := gavelconfig.Parse(data)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "name")
}

func TestParseShouldRejectMissingProjects(t *testing.T) {
	data := []byte(`
name: my-monorepo
`)

	_, err := gavelconfig.Parse(data)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "at least one project")
}

func TestParseShouldRejectProjectWithEmptyName(t *testing.T) {
	data := []byte(`
name: my-monorepo
projects:
  - name: ""
    pattern: //backend/...
`)

	_, err := gavelconfig.Parse(data)
	assert.Error(t, err)
}

func TestParseShouldRejectProjectWithEmptyPattern(t *testing.T) {
	data := []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: ""
`)

	_, err := gavelconfig.Parse(data)
	assert.Error(t, err)
}

func TestParseShouldRejectDuplicatePatterns(t *testing.T) {
	data := []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: //backend/...
  - name: backend-copy
    pattern: //backend/...
`)

	_, err := gavelconfig.Parse(data)
	assert.Error(t, err)
}

func TestParseShouldRejectTwoProjectsWhoseNamesGiveTheSameKey(t *testing.T) {
	data := []byte(`
name: my-monorepo
projects:
  - name: Back End
    pattern: //backend/...
  - name: back_end
    pattern: //other/...
`)

	_, err := gavelconfig.Parse(data)

	require.ErrorIs(t, err, gavelconfig.ErrParseConfig)
	assert.Contains(t, err.Error(), `projects[1] "back_end"`)
	assert.Contains(t, err.Error(), `projects[0] "Back End"`)
	assert.Contains(t, err.Error(), "back-end")
}

func TestParseShouldProduceQualityGateWithMinNewCodeCoverage(t *testing.T) {
	data := []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: //backend/...
    quality_gate:
      new_code_coverage:
        min: 80
`)

	config, err := gavelconfig.Parse(data)
	require.NoError(t, err)

	qg := config.Projects()[0].GatePolicy()
	rules := qg.Rules()
	require.Len(t, rules, 1)

	rule := rules[0]
	assert.Equal(t, evidence.SubtypeNewCodeCoverage.String(), rule.Subtype())
	assert.Equal(t, gatepolicy.StrategyMinNewCodeCoverage, rule.Strategy())
}

func TestParseShouldRejectInvalidMinNewCodeCoverage(t *testing.T) {
	data := []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: //backend/...
    quality_gate:
      new_code_coverage:
        min: 150
`)

	_, err := gavelconfig.Parse(data)
	assert.Error(t, err)
}

func TestParseShouldRejectInvalidMinCoverage(t *testing.T) {
	data := []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: //backend/...
    quality_gate:
      coverage:
        min: 150
`)

	_, err := gavelconfig.Parse(data)
	assert.Error(t, err)
}

func TestParseShouldRejectNegativeMaxFindings(t *testing.T) {
	data := []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: //backend/...
    quality_gate:
      findings:
        max_error: -1
`)

	_, err := gavelconfig.Parse(data)
	assert.Error(t, err)
}

func TestParseShouldLinkProjectRefsToGavelspace(t *testing.T) {
	data := []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: //backend/...
  - name: frontend
    pattern: //web/...
`)

	config, err := gavelconfig.Parse(data)
	require.NoError(t, err)

	gs := config.Gavelspace()
	refs := gs.Projects()
	require.Len(t, refs, 2)

	assert.Equal(t, config.Projects()[0].ID(), refs[0].ID())
	assert.Equal(t, "//backend/...", refs[0].TargetPattern())

	assert.Equal(t, config.Projects()[1].ID(), refs[1].ID())
	assert.Equal(t, "//web/...", refs[1].TargetPattern())
}

func coverageOptionsOf(t *testing.T, config gavelconfig.WorkspaceConfig) analysisplan.CoverageOptions {
	t.Helper()
	plan, found := config.Workspace().PlanOf(config.Projects()[0].ID())
	require.True(t, found)
	return plan.CoverageOptions()
}

func TestParseShouldPutCoverageOptionsInThePlanOfTheProject(t *testing.T) {
	data := []byte(`
name: mono
projects:
  - name: backend
    pattern: //backend/...
    coverage_options:
      test_size_filters: "small,medium,large"
      test_tag_filters: "-integration,-manual"
      instrumentation_filter: "//backend/..."
`)

	config, err := gavelconfig.Parse(data)
	require.NoError(t, err)

	opts := coverageOptionsOf(t, config)
	assert.Equal(t, "small,medium,large", opts.TestSizeFilters())
	assert.Equal(t, "-integration,-manual", opts.TestTagFilters())
	assert.Equal(t, "//backend/...", opts.InstrumentationFilter())
	assert.NotEqual(t, analysisplan.CoverageOptions{}, opts)
}

func TestParseShouldLeaveTheDefaultOptionsWhenNoneAreDeclared(t *testing.T) {
	data := []byte(`
name: mono
projects:
  - name: backend
    pattern: //backend/...
`)

	config, err := gavelconfig.Parse(data)
	require.NoError(t, err)

	assert.Equal(t, analysisplan.CoverageOptions{}, coverageOptionsOf(t, config))
}

func TestParseShouldAcceptPartialCoverageOptions(t *testing.T) {
	data := []byte(`
name: mono
projects:
  - name: backend
    pattern: //backend/...
    coverage_options:
      test_size_filters: "small"
`)

	config, err := gavelconfig.Parse(data)
	require.NoError(t, err)

	opts := coverageOptionsOf(t, config)
	assert.Equal(t, "small", opts.TestSizeFilters())
	assert.Equal(t, "", opts.TestTagFilters())
	assert.Equal(t, "", opts.InstrumentationFilter())
}

func TestParseShouldRejectInvalidCoverageOptions(t *testing.T) {
	tests := []struct {
		name    string
		options string
		message string
	}{
		{name: "unknownTestSize", options: `test_size_filters: "huge"`, message: "test_size_filters"},
		{name: "spaceInTestSizes", options: `test_size_filters: "small, medium"`, message: "test_size_filters"},
		{name: "spaceInTagFilter", options: `test_tag_filters: "-a -b"`, message: "test_tag_filters"},
		{name: "lineBreakInInstrumentationFilter", options: "instrumentation_filter: \"//a/...\\n\"", message: "instrumentation_filter"},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			data := []byte("name: mono\nprojects:\n  - name: backend\n    pattern: //backend/...\n    coverage_options:\n      " + tcase.options + "\n")

			_, err := gavelconfig.Parse(data)

			require.ErrorIs(t, err, gavelconfig.ErrParseConfig)
			require.ErrorIs(t, err, analysisplan.ErrInvalidCoverageOptions)
			assert.Contains(t, err.Error(), tcase.message)
			assert.Contains(t, err.Error(), "backend")
		})
	}
}

func TestParseShouldRejectRemovedFindingsSource(t *testing.T) {
	for _, value := range []string{"auto", "gavel", "rules_lint"} {
		t.Run(value, func(t *testing.T) {
			data := []byte("name: mono\nfindings_source: " + value + "\nprojects:\n  - name: svc\n    pattern: //svc/...\n")

			_, err := gavelconfig.Parse(data)

			require.Error(t, err)
			assert.ErrorIs(t, err, gavelconfig.ErrParseConfig)
			assert.Contains(t, err.Error(), "findings_source was removed")
			assert.Contains(t, err.Error(), "docs/configuration.md#bridges")
		})
	}
}

func TestParseShouldAcceptBazelConfig(t *testing.T) {
	data := []byte(`
name: mono
bazel_config: [remote]
projects:
  - name: svc
    pattern: //svc/...
`)

	config, err := gavelconfig.Parse(data)

	require.NoError(t, err)
	assert.Equal(t, []string{"remote"}, config.Workspace().BazelConfigs())
}

func TestParseShouldAcceptMultipleBazelConfigs(t *testing.T) {
	data := []byte(`
name: mono
bazel_config: [remote, ci]
projects:
  - name: svc
    pattern: //svc/...
`)

	config, err := gavelconfig.Parse(data)

	require.NoError(t, err)
	assert.Equal(t, []string{"remote", "ci"}, config.Workspace().BazelConfigs())
}

func TestParseShouldDefaultBazelConfigToEmpty(t *testing.T) {
	data := []byte(`
name: mono
projects:
  - name: svc
    pattern: //svc/...
`)

	config, err := gavelconfig.Parse(data)

	require.NoError(t, err)
	assert.Empty(t, config.Workspace().BazelConfigs())
}

func TestParseShouldRejectInvalidBazelConfigName(t *testing.T) {
	data := []byte(`
name: mono
bazel_config: ["-bad"]
projects:
  - name: svc
    pattern: //svc/...
`)

	_, err := gavelconfig.Parse(data)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "bazel_config")
	assert.Contains(t, err.Error(), "-bad")
}

func TestParseFileNonexistentPathReturnsReadConfigError(t *testing.T) {
	_, err := gavelconfig.ParseFile("/nonexistent/path/gavel.yaml")
	require.Error(t, err)
	assert.ErrorIs(t, err, gavelconfig.ErrReadConfig)
	assert.Equal(t, failure.Validation, failure.Of(err))
}

func TestParseInvalidYAMLReturnsParseConfigError(t *testing.T) {
	_, err := gavelconfig.Parse([]byte(`{invalid yaml`))
	require.Error(t, err)
	assert.ErrorIs(t, err, gavelconfig.ErrParseConfig)
	assert.Equal(t, failure.Validation, failure.Of(err))
}

func TestParseDomainErrorsAreClassifiedAsParseConfig(t *testing.T) {
	cases := []struct {
		name string
		data []byte
	}{
		{
			name: "invalid gavelspace name",
			data: []byte(`
name: ""
projects:
  - name: backend
    pattern: //backend/...
`),
		},
		{
			name: "invalid project pattern",
			data: []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: ""
`),
		},
		{
			name: "invalid tooling language (empty)",
			data: []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: //backend/...
    tooling:
      "  ": [golangci-lint]
`),
		},
		{
			name: "tooling language with no tools",
			data: []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: //backend/...
    tooling:
      go: []
`),
		},
		{
			name: "invalid quality_gate license (empty forbidden list)",
			data: []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: //backend/...
    quality_gate:
      license:
        forbidden: []
`),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := gavelconfig.Parse(tc.data)
			require.Error(t, err)
			assert.ErrorIs(t, err, gavelconfig.ErrParseConfig,
				"every error path out of Parse must wrap ErrParseConfig")
			assert.Equal(t, failure.Validation, failure.Of(err))
		})
	}
}

func TestParseShouldMakeEveryProjectFollowTheConfiguredDefaultBranch(t *testing.T) {
	data := []byte(`
name: my-monorepo
default_branch: develop
projects:
  - name: backend
    pattern: //backend/...
  - name: frontend
    pattern: //web/...
`)

	config, err := gavelconfig.Parse(data)
	require.NoError(t, err)

	require.Len(t, config.Projects(), 2)
	for _, project := range config.Projects() {
		assert.Equal(t, "develop", project.DefaultBranch(), "default branch of %q", project.Name())
	}
}

func TestParseShouldKeepMainWhenNoDefaultBranchIsConfigured(t *testing.T) {
	data := []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: //backend/...
`)

	config, err := gavelconfig.Parse(data)
	require.NoError(t, err)

	assert.Equal(t, "main", config.Projects()[0].DefaultBranch())
}

func TestParseShouldRejectABlankDefaultBranch(t *testing.T) {
	for _, value := range []string{`""`, `"   "`} {
		data := []byte("name: my-monorepo\ndefault_branch: " + value + "\nprojects:\n  - name: backend\n    pattern: //backend/...\n")

		_, err := gavelconfig.Parse(data)

		require.ErrorIs(t, err, gavelconfig.ErrParseConfig, value)
		assert.Contains(t, err.Error(), "default_branch: ")
		assert.NotContains(t, err.Error(), "not found in type")
	}
}
