package gavelconfig_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bazelbuild/rules_go/go/runfiles"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/domain/failure"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/analysisplan"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/declaration"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/declaredproject"
	"github.com/usegavel/gavel/core/workspace/infrastructure/gavelconfig"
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

func only(t *testing.T, config declaration.Declaration) declaredproject.Project {
	t.Helper()
	projects := config.Projects().List()
	require.Len(t, projects, 1)
	return projects[0]
}

func parseOne(t *testing.T, projectYAML string) declaredproject.Project {
	t.Helper()
	config, err := gavelconfig.Parse([]byte("name: my-monorepo\nprojects:\n  - name: backend\n    pattern: //backend/...\n" + projectYAML))
	require.NoError(t, err)
	return only(t, config)
}

func TestParseGavelProjectYaml(t *testing.T) {
	config, err := gavelconfig.ParseFile(locateGavelYaml(t))
	require.NoError(t, err)

	assert.Equal(t, "gavel", config.Name().String())
	projects := config.Projects().List()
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

func TestParseShouldDeclareTheProjectsInTheOrderOfTheFile(t *testing.T) {
	data := []byte(`
name: my-monorepo
projects:
  - name: backend
    pattern: //backend/...
    tooling: {java: [pmd], python: [ruff]}
  - name: frontend
    pattern: //web/...
    tooling: {typescript: [eslint]}
`)

	config, err := gavelconfig.Parse(data)

	require.NoError(t, err)
	assert.Equal(t, "my-monorepo", config.Name().String())
	projects := config.Projects().List()
	require.Len(t, projects, 2)
	assert.Equal(t, "backend", projects[0].Name())
	assert.Equal(t, "//backend/...", projects[0].Pattern().String())
	assert.Equal(t, []string{"java", "python"}, projects[0].Languages())
	assert.Equal(t, map[string][]string{"java": {"pmd"}, "python": {"ruff"}}, projects[0].Plan().Selection())
	assert.Equal(t, "frontend", projects[1].Name())
	assert.Equal(t, []string{"typescript"}, projects[1].Languages())
}

func TestParseShouldKeepCommonToolsInTheSelectionButOutOfTheLanguages(t *testing.T) {
	backend := parseOne(t, "    tooling: {common: [nocomments], go: [golangci-lint]}\n")

	assert.Equal(t, []string{"go"}, backend.Languages())
	assert.Equal(t, map[string][]string{"common": {"nocomments"}, "go": {"golangci-lint"}}, backend.Plan().Selection())
}

func TestParseShouldKeepAProjectWithOnlyCommonToolsSelected(t *testing.T) {
	backend := parseOne(t, "    tooling: {common: [nocomments]}\n")

	assert.Empty(t, backend.Languages())
	assert.Equal(t, map[string][]string{"common": {"nocomments"}}, backend.Plan().Selection())
}

func TestParseShouldKeepTheLanguagesAsDeclaredInAlphabeticalOrder(t *testing.T) {
	backend := parseOne(t, "    tooling: {typescript: [eslint], python: [ruff], go: [archtest]}\n")

	assert.Equal(t, []string{"go", "python", "typescript"}, backend.Languages())
}

func TestParseShouldRejectAToolingEntryWithNoTools(t *testing.T) {
	for _, tooling := range []string{"{common: []}", "{go: []}", "{go: }"} {
		t.Run(tooling, func(t *testing.T) {
			data := []byte("name: my-monorepo\nprojects:\n  - name: backend\n    pattern: //backend/...\n    tooling: " + tooling + "\n")

			_, err := gavelconfig.Parse(data)

			require.Error(t, err)
			require.ErrorIs(t, err, loaddeclaration.ErrInvalidDeclaration)
			assert.Contains(t, err.Error(), `projects[0] "backend": tooling: language`)
			assert.Contains(t, err.Error(), "must list at least one tool")
		})
	}
}

func TestParseShouldProduceProjectWithExcludePatterns(t *testing.T) {
	backend := parseOne(t, "    exclude:\n      - //backend/gen/...\n")

	assert.Equal(t, []string{"//backend/gen/..."}, excludesOf(backend.Plan()))
}

func TestParseShouldRejectExcludeOutsideProjectScope(t *testing.T) {
	data := []byte("name: my-monorepo\nprojects:\n  - name: backend\n    pattern: //backend/...\n    exclude:\n      - //web/...\n")

	_, err := gavelconfig.Parse(data)

	require.ErrorIs(t, err, projectvo.ErrInvalidProject)
	assert.Contains(t, err.Error(), `projects[0] "backend": exclude: `)
}

func TestParseShouldRejectAnExcludeThatIsNotABazelPattern(t *testing.T) {
	data := []byte("name: my-monorepo\nprojects:\n  - name: backend\n    pattern: //backend/...\n    exclude: [nope]\n")

	_, err := gavelconfig.Parse(data)

	require.ErrorIs(t, err, analysisplan.ErrInvalidPlan)
	assert.Contains(t, err.Error(), `exclude "nope" is not a valid Bazel pattern`)
}

func TestParseShouldDeclareNoGateWhenThereIsNone(t *testing.T) {
	assert.Empty(t, parseOne(t, "").Gate())
}

func TestParseShouldDeclareFindingsWithoutThresholds(t *testing.T) {
	rules := parseOne(t, "    quality_gate:\n      findings: {}\n").Gate()

	require.Len(t, rules, 1)
	assert.Equal(t, declaredproject.KindFindings, rules[0].Kind())
	assert.Nil(t, rules[0].MaxError())
	assert.Nil(t, rules[0].MaxWarning())
	assert.Nil(t, rules[0].MaxNote())
	assert.Nil(t, rules[0].MinResolved())
}

func TestParseShouldDeclareFindingsWithNothingUnderIt(t *testing.T) {
	rules := parseOne(t, "    quality_gate:\n      findings:\n").Gate()

	require.Len(t, rules, 1)
	assert.Equal(t, declaredproject.KindFindings, rules[0].Kind())
	assert.Nil(t, rules[0].MaxError())
}

func TestParseShouldDeclareARuleWithoutItsMinimumAsWithoutIt(t *testing.T) {
	rules := parseOne(t, "    quality_gate:\n      coverage: {min_delta: 0}\n      new_code_coverage:\n      architecture_violations: {}\n").Gate()

	require.Len(t, rules, 3)
	assert.Nil(t, rules[0].Min())
	assert.Nil(t, rules[1].Min())
	assert.Nil(t, rules[2].Max())
}

func TestParseShouldRefuseAGateWithNoRules(t *testing.T) {
	for _, written := range []string{"    quality_gate:\n", "    quality_gate: {}\n", "    quality_gate: ~\n"} {
		_, err := gavelconfig.Parse([]byte("name: my-monorepo\nprojects:\n  - name: backend\n    pattern: //backend/...\n" + written))

		require.ErrorIs(t, err, loaddeclaration.ErrInvalidDeclaration, written)
		assert.Contains(t, err.Error(), `projects[0] "backend": quality_gate: has no rules`)
	}
}

func TestParseShouldDeclareFindingsThresholdsAndMinResolved(t *testing.T) {
	rules := parseOne(t, "    quality_gate:\n      findings:\n        max_error: 0\n        max_warning: 10\n        max_note: 50\n        min_resolved: 5\n").Gate()

	require.Len(t, rules, 1)
	require.NotNil(t, rules[0].MaxError())
	assert.Equal(t, 0, *rules[0].MaxError())
	require.NotNil(t, rules[0].MaxWarning())
	assert.Equal(t, 10, *rules[0].MaxWarning())
	require.NotNil(t, rules[0].MaxNote())
	assert.Equal(t, 50, *rules[0].MaxNote())
	require.NotNil(t, rules[0].MinResolved())
	assert.Equal(t, 5, *rules[0].MinResolved())
}

func TestParseShouldDeclareCoverageWithItsDelta(t *testing.T) {
	rules := parseOne(t, "    quality_gate:\n      coverage:\n        min: 80\n        min_delta: 0\n").Gate()

	require.Len(t, rules, 1)
	assert.Equal(t, declaredproject.KindCoverage, rules[0].Kind())
	require.NotNil(t, rules[0].Min())
	assert.InDelta(t, 80.0, *rules[0].Min(), 0)
	require.NotNil(t, rules[0].MinDelta())
	assert.InDelta(t, 0.0, *rules[0].MinDelta(), 0)
}

func TestParseShouldDeclareNewCodeCoverage(t *testing.T) {
	rules := parseOne(t, "    quality_gate:\n      new_code_coverage:\n        min: 75\n").Gate()

	require.Len(t, rules, 1)
	assert.Equal(t, declaredproject.KindNewCodeCoverage, rules[0].Kind())
	require.NotNil(t, rules[0].Min())
	assert.InDelta(t, 75.0, *rules[0].Min(), 0)
}

func TestParseShouldDeclareArchitectureViolations(t *testing.T) {
	rules := parseOne(t, "    quality_gate:\n      architecture_violations:\n        max: 2\n        min_resolved: 3\n").Gate()

	require.Len(t, rules, 1)
	assert.Equal(t, declaredproject.KindArchitectureViolations, rules[0].Kind())
	require.NotNil(t, rules[0].Max())
	assert.Equal(t, 2, *rules[0].Max())
	require.NotNil(t, rules[0].MinResolved())
	assert.Equal(t, 3, *rules[0].MinResolved())
}

func TestParseShouldDeclareTheForbiddenLicenses(t *testing.T) {
	rules := parseOne(t, "    quality_gate:\n      license:\n        forbidden:\n          - GPL-3.0\n          - AGPL-3.0\n").Gate()

	require.Len(t, rules, 1)
	assert.Equal(t, declaredproject.KindLicense, rules[0].Kind())
	assert.Equal(t, []string{"GPL-3.0", "AGPL-3.0"}, rules[0].Forbidden())
}

func TestParseShouldDeclareEveryRuleInTheOrderOfTheGate(t *testing.T) {
	rules := parseOne(t, "    quality_gate:\n      license:\n        forbidden: [GPL-3.0]\n      architecture_violations:\n        max: 0\n      new_code_coverage:\n        min: 80\n      coverage:\n        min: 80\n      findings:\n        max_error: 0\n").Gate()

	kinds := make([]declaredproject.GateKind, 0, len(rules))
	for _, rule := range rules {
		kinds = append(kinds, rule.Kind())
	}
	assert.Equal(t, []declaredproject.GateKind{
		declaredproject.KindFindings,
		declaredproject.KindCoverage,
		declaredproject.KindNewCodeCoverage,
		declaredproject.KindArchitectureViolations,
		declaredproject.KindLicense,
	}, kinds)
}

func TestParseShouldLeaveTheRulesOfTheGateToTheProjectContext(t *testing.T) {
	rules := parseOne(t, "    quality_gate:\n      findings:\n        max_error: -1\n      coverage:\n        min: 150\n      license:\n        forbidden: []\n").Gate()

	assert.Len(t, rules, 3)
}

func TestParseShouldProduceServerConfig(t *testing.T) {
	data := []byte(`
name: my-monorepo
server:
  url: https://gavel.example.com
  token: secret
projects:
  - name: backend
    pattern: //backend/...
`)

	config, err := gavelconfig.Parse(data)

	require.NoError(t, err)
	assert.Equal(t, "https://gavel.example.com", config.Workspace().Server().URL())
	assert.Equal(t, "secret", config.Workspace().Server().Token())
}

func TestParseShouldRejectAServerAddressThatIsNotHttp(t *testing.T) {
	cases := map[string]struct {
		server  string
		message string
	}{
		"without scheme":         {"  url: localhost:8080\n  token: secret\n", `parse gavel config: server: invalid server: the address "localhost:8080" must start with http:// or https://`},
		"another scheme":         {"  url: ftp://gavel.example.com\n", `parse gavel config: server: invalid server: the address "ftp://gavel.example.com" must start with http:// or https://`},
		"a token without an url": {"  token: secret\n", "parse gavel config: server: invalid server: a token is written without a url"},
		"a query":                {"  url: https://gavel.example.com?x=1\n", "parse gavel config: server: invalid server: the address must not have a query or a fragment"},
	}
	for name, scenario := range cases {
		t.Run(name, func(t *testing.T) {
			data := []byte("name: my-monorepo\nserver:\n" + scenario.server + "projects:\n  - name: backend\n    pattern: //backend/...\n")

			_, err := gavelconfig.Parse(data)

			require.ErrorIs(t, err, loaddeclaration.ErrInvalidDeclaration)
			require.EqualError(t, err, scenario.message)
			assert.NotContains(t, err.Error(), "secret")
		})
	}
}

func TestParseShouldKeepThePrefixOfTheBazelConfigsForThemAlone(t *testing.T) {
	_, err := gavelconfig.Parse([]byte("name: my-monorepo\nbazel_config: [\"a b\"]\nprojects:\n  - name: backend\n    pattern: //backend/...\n"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "bazel_config: ")
}

func TestParseShouldAcceptConfigWithoutServer(t *testing.T) {
	config, err := gavelconfig.Parse([]byte("name: my-monorepo\nprojects:\n  - name: backend\n    pattern: //backend/...\n"))

	require.NoError(t, err)
	assert.False(t, config.Workspace().Server().IsConfigured())
}

func TestParseShouldRejectEmptyName(t *testing.T) {
	_, err := gavelconfig.Parse([]byte("name: \"\"\nprojects:\n  - name: backend\n    pattern: //backend/...\n"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "name")
}

func TestParseShouldRejectMissingProjects(t *testing.T) {
	_, err := gavelconfig.Parse([]byte("name: my-monorepo\n"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "at least one project")
}

func TestParseShouldRejectProjectWithEmptyPattern(t *testing.T) {
	_, err := gavelconfig.Parse([]byte("name: my-monorepo\nprojects:\n  - name: backend\n    pattern: \"\"\n"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), `projects[0] "backend": pattern: `)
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

	require.ErrorIs(t, err, loaddeclaration.ErrInvalidDeclaration)
	require.ErrorIs(t, err, declaredproject.ErrDuplicateTargetPattern)
	assert.Contains(t, err.Error(), `projects[1] "backend-copy"`)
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

	require.ErrorIs(t, err, loaddeclaration.ErrInvalidDeclaration)
	assert.Contains(t, err.Error(), `projects[1] "back_end"`)
	assert.Contains(t, err.Error(), `projects[0] "Back End"`)
	assert.Contains(t, err.Error(), "back-end")
}

func TestParseShouldLeaveTheNameOfAProjectToTheProjectContext(t *testing.T) {
	config, err := gavelconfig.Parse([]byte("name: my-monorepo\nprojects:\n  - name: \"\"\n    pattern: //backend/...\n"))

	require.NoError(t, err)
	assert.Equal(t, "", only(t, config).Name())
}

func TestParseShouldPutCoverageOptionsInThePlanOfTheProject(t *testing.T) {
	backend := parseOne(t, "    coverage_options:\n      test_size_filters: \"small,medium,large\"\n      test_tag_filters: \"-integration,-manual\"\n      instrumentation_filter: \"//backend/...\"\n")

	opts := backend.Plan().CoverageOptions()
	assert.Equal(t, "small,medium,large", opts.TestSizeFilters())
	assert.Equal(t, "-integration,-manual", opts.TestTagFilters())
	assert.Equal(t, "//backend/...", opts.InstrumentationFilter())
	assert.NotEqual(t, analysisplan.CoverageOptions{}, opts)
}

func TestParseShouldLeaveTheDefaultOptionsWhenNoneAreDeclared(t *testing.T) {
	assert.Equal(t, analysisplan.CoverageOptions{}, parseOne(t, "").Plan().CoverageOptions())
}

func TestParseShouldAcceptPartialCoverageOptions(t *testing.T) {
	opts := parseOne(t, "    coverage_options:\n      test_size_filters: \"small\"\n").Plan().CoverageOptions()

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

			require.ErrorIs(t, err, loaddeclaration.ErrInvalidDeclaration)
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
			require.ErrorIs(t, err, loaddeclaration.ErrInvalidDeclaration)
			assert.Contains(t, err.Error(), "findings_source was removed")
			assert.Contains(t, err.Error(), "docs/configuration.md#bridges")
		})
	}
}

func TestParseShouldAcceptBazelConfig(t *testing.T) {
	config, err := gavelconfig.Parse([]byte("name: mono\nbazel_config: [remote, ci]\nprojects:\n  - name: svc\n    pattern: //svc/...\n"))

	require.NoError(t, err)
	assert.Equal(t, []string{"remote", "ci"}, config.Workspace().BazelConfigs())
}

func TestParseShouldDefaultBazelConfigToEmpty(t *testing.T) {
	config, err := gavelconfig.Parse([]byte("name: mono\nprojects:\n  - name: svc\n    pattern: //svc/...\n"))

	require.NoError(t, err)
	assert.Empty(t, config.Workspace().BazelConfigs())
}

func TestParseShouldRejectInvalidBazelConfigName(t *testing.T) {
	_, err := gavelconfig.Parse([]byte("name: mono\nbazel_config: [\"-bad\"]\nprojects:\n  - name: svc\n    pattern: //svc/...\n"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "bazel_config")
	assert.Contains(t, err.Error(), "-bad")
}

func TestParseFileNonexistentPathReturnsReadConfigError(t *testing.T) {
	_, err := gavelconfig.ParseFile("/nonexistent/path/gavel.yaml")
	require.Error(t, err)
	require.ErrorIs(t, err, gavelconfig.ErrReadConfig)
	assert.Equal(t, failure.Validation, failure.Of(err))
}

func TestParseInvalidYAMLReturnsParseConfigError(t *testing.T) {
	_, err := gavelconfig.Parse([]byte(`{invalid yaml`))
	require.Error(t, err)
	require.ErrorIs(t, err, loaddeclaration.ErrInvalidDeclaration)
	assert.Equal(t, failure.Validation, failure.Of(err))
}

func TestParseDeclarationErrorsAreClassifiedAsParseConfig(t *testing.T) {
	cases := map[string]string{
		"invalid gavelspace name":   "name: \"\"\nprojects:\n  - name: backend\n    pattern: //backend/...\n",
		"invalid project pattern":   "name: my-monorepo\nprojects:\n  - name: backend\n    pattern: \"\"\n",
		"tooling language no tools": "name: my-monorepo\nprojects:\n  - name: backend\n    pattern: //backend/...\n    tooling:\n      go: []\n",
		"repeated pattern":          "name: my-monorepo\nprojects:\n  - name: a\n    pattern: //a/...\n  - name: b\n    pattern: //a/...\n",
		"repeated key":              "name: my-monorepo\nprojects:\n  - name: a b\n    pattern: //a/...\n  - name: a-b\n    pattern: //b/...\n",
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := gavelconfig.Parse([]byte(data))

			require.Error(t, err)
			require.ErrorIs(t, err, loaddeclaration.ErrInvalidDeclaration, "every error path out of Parse must wrap ErrParseConfig")
			assert.Equal(t, failure.Validation, failure.Of(err))
		})
	}
}

func TestParseShouldDeclareTheConfiguredDefaultBranchForEveryProject(t *testing.T) {
	data := []byte("name: my-monorepo\ndefault_branch: develop\nprojects:\n  - name: backend\n    pattern: //backend/...\n  - name: frontend\n    pattern: //web/...\n")

	config, err := gavelconfig.Parse(data)

	require.NoError(t, err)
	require.Len(t, config.Projects().List(), 2)
	for _, project := range config.Projects().List() {
		branch, declared := project.DefaultBranch()
		assert.True(t, declared, "default branch of %q", project.Name())
		assert.Equal(t, "develop", branch)
	}
}

func TestParseShouldDeclareNoBranchWhenNoDefaultBranchIsConfigured(t *testing.T) {
	_, declared := parseOne(t, "").DefaultBranch()

	assert.False(t, declared)
}

func TestParseShouldKeepABlankDefaultBranchAsDeclared(t *testing.T) {
	for _, value := range []string{`""`, `"   "`} {
		data := []byte("name: my-monorepo\ndefault_branch: " + value + "\nprojects:\n  - name: backend\n    pattern: //backend/...\n")

		config, err := gavelconfig.Parse(data)

		require.NoError(t, err, value)
		_, declared := only(t, config).DefaultBranch()
		assert.True(t, declared, value)
	}
}

func TestParseDecidesWhichExcludesBelongToThePattern(t *testing.T) {
	tests := []struct {
		pattern string
		exclude string
		valid   bool
	}{
		{"//app/...", "//app:legacy", true},
		{"//app/...", "//app/gen:all", true},
		{"//app/...", "//app/gen", true},
		{"//app", "//app-other/...", false},
		{"//app:lib", "//app:library", false},
		{"//app", "//app/...", false},
		{"//app", "//app:app", true},
	}
	for _, tcase := range tests {
		t.Run(tcase.pattern+" minus "+tcase.exclude, func(t *testing.T) {
			data := []byte("name: my-monorepo\nprojects:\n  - name: backend\n    pattern: " + tcase.pattern + "\n    exclude:\n      - " + tcase.exclude + "\n")

			config, err := gavelconfig.Parse(data)

			if tcase.valid {
				require.NoError(t, err)
				assert.Equal(t, []string{tcase.exclude}, excludesOf(only(t, config).Plan()))
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), `projects[0] "backend": exclude: `)
			assert.Contains(t, err.Error(), tcase.exclude)
		})
	}
}

func TestParseShouldRefuseASecondYAMLDocument(t *testing.T) {
	data := []byte("name: my-monorepo\nprojects:\n  - name: backend\n    pattern: //backend/...\n---\nname: other\n")

	_, err := gavelconfig.Parse(data)

	require.ErrorIs(t, err, loaddeclaration.ErrInvalidDeclaration)
	assert.Contains(t, err.Error(), "second YAML document")
}

func TestParseShouldAcceptAFileThatStartsWithTheDocumentMarker(t *testing.T) {
	data := []byte("---\nname: my-monorepo\nprojects:\n  - name: backend\n    pattern: //backend/...\n")

	_, err := gavelconfig.Parse(data)

	require.NoError(t, err)
}

func TestParse_AMisspelledKeySaysTheLineAndTheKey(t *testing.T) {
	_, err := gavelconfig.Parse([]byte("nme: repo\nprojects: []\n"))

	require.ErrorIs(t, err, loaddeclaration.ErrInvalidDeclaration)
	assert.Contains(t, err.Error(), `line 1: the key "nme" is not one this file knows`)
	assert.NotContains(t, err.Error(), "configDTO")
	assert.NotContains(t, err.Error(), "unmarshal")
}

func TestParse_AMisspelledKeyOfAProjectSaysItsLine(t *testing.T) {
	_, err := gavelconfig.Parse([]byte("name: repo\nprojects:\n  - name: api\n    patern: //...\n"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), `line 4: the key "patern" is not one this file knows`)
}

func TestParse_AnEmptyFileIsAnEmptyFile(t *testing.T) {
	for _, text := range []string{"", "\n", "# nothing\n"} {
		_, err := gavelconfig.Parse([]byte(text))

		require.ErrorIs(t, err, loaddeclaration.ErrInvalidDeclaration)
		assert.Contains(t, err.Error(), "the file is empty")
		assert.NotContains(t, err.Error(), "EOF")
	}
}

func TestParse_AProjectWithoutToolingIsDeclaredAndHasNoTools(t *testing.T) {
	declared, err := gavelconfig.Parse([]byte("name: repo\nprojects:\n  - name: api\n    pattern: //api/...\n"))

	require.NoError(t, err)
	projects := declared.Projects().List()
	require.Len(t, projects, 1)
	assert.Empty(t, projects[0].Plan().Selection())
}

const writtenInTheFile = "gav_Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3x"

func TestParseRefusesATokenWrittenAnywhereButInTheTokenOfTheServer(t *testing.T) {
	declare := func(server, extra string) string {
		return "name: shop\n" + server + "projects:\n  - name: api\n    pattern: //...\n    tooling:\n      go: [golangci-lint]\n" + extra
	}
	good := declare("server:\n  url: https://gavel.example\n  token: "+writtenInTheFile+"\n", "")
	_, err := gavelconfig.Parse([]byte(good))
	require.NoError(t, err)

	for name, text := range map[string]string{
		"a key":          declare("", "    "+writtenInTheFile+": x\n"),
		"the address":    declare("server:\n  url: "+writtenInTheFile+"\n", ""),
		"a branch":       "default_branch: " + writtenInTheFile + "\n" + declare("", ""),
		"a pattern":      strings.Replace(declare("", ""), "//...", "//"+writtenInTheFile+"/...", 1),
		"a bazel config": "bazel_config: [" + writtenInTheFile + "]\n" + declare("", ""),
		"a tool":         strings.Replace(declare("", ""), "golangci-lint", writtenInTheFile, 1),
		"an alias":       strings.Replace(declare("", ""), "name: shop", "name: *"+writtenInTheFile, 1),
		"a comment":      declare("", "# "+writtenInTheFile+"\n"),
	} {
		_, err := gavelconfig.Parse([]byte(text))

		require.Error(t, err, name)
		require.ErrorIs(t, err, loaddeclaration.ErrInvalidDeclaration, name)
		assert.NotContains(t, err.Error(), "Ab3Ab3", name)
		assert.Contains(t, err.Error(), "server.token", name)
	}
}
