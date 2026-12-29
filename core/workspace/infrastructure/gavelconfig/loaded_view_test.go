package gavelconfig_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/application/create"
	projectmemory "github.com/usegavel/gavel/core/project/infrastructure/memory"
	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
	"github.com/usegavel/gavel/core/workspace/application/registerdeclared"
	"github.com/usegavel/gavel/core/workspace/infrastructure/gavelconfig"
	"github.com/usegavel/gavel/core/workspace/infrastructure/installer"
	"github.com/usegavel/gavel/core/workspace/infrastructure/projectregistry"
)

func loadHandler(t *testing.T) (*loaddeclaration.Handler, *registerdeclared.Handler) {
	t.Helper()
	registry := projectregistry.New(create.NewHandler(projectmemory.NewProjectRepository()))
	return loaddeclaration.NewHandler(gavelconfig.NewWorkspaceFinder(), registry, installer.NewInstaller()), registerdeclared.NewHandler(registry)
}

func writeConfig(t *testing.T, data string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "gavel.yaml")
	require.NoError(t, os.WriteFile(path, []byte(data), 0o600))
	return path
}

func load(t *testing.T, data string, opts ...loaddeclaration.QueryOption) (loaddeclaration.Result, error) {
	t.Helper()
	handler, _ := loadHandler(t)
	query, err := loaddeclaration.NewQuery(t.TempDir(), append([]loaddeclaration.QueryOption{loaddeclaration.WithConfigPath(writeConfig(t, data))}, opts...)...)
	require.NoError(t, err)
	result, err := handler.Execute(context.Background(), query)
	if err != nil {
		return loaddeclaration.Result{}, fmt.Errorf("load the declared projects: %w", err)
	}
	return result, nil
}

func TestLoadedWorkspaceViewCarriesTheConfiguredDefaultBranch(t *testing.T) {
	result, err := load(t, "name: my-monorepo\ndefault_branch: master\nprojects:\n  - name: backend\n    pattern: //backend/...\n")

	require.NoError(t, err)
	require.Len(t, result.View.Projects, 1)
	assert.Equal(t, "master", result.View.Projects[0].DefaultBranch)
}

func TestLoadedWorkspaceViewKeepsMainWhenNoDefaultBranchIsConfigured(t *testing.T) {
	result, err := load(t, "name: my-monorepo\nprojects:\n  - name: backend\n    pattern: //backend/...\n")

	require.NoError(t, err)
	assert.Equal(t, "main", result.View.Projects[0].DefaultBranch)
}

func TestLoadedWorkspaceViewDescribesTheProjectsAsTheProjectContextHoldsThem(t *testing.T) {
	result, err := load(t, `
name: my-monorepo
projects:
  - name: Web App
    pattern: //web/...
    tooling:
      common: [nocomments]
      go: [golangci-lint]
      typescript: [eslint]
    quality_gate:
      findings:
        max_error: 1
      coverage:
        min: 80
        min_delta: -1.5
`)

	require.NoError(t, err)
	project := result.View.Projects[0]
	assert.Equal(t, "web-app", project.Key)
	assert.Equal(t, "Web App", project.Name)
	assert.Equal(t, []string{"go", "typescript"}, project.Languages)
	assert.Equal(t, map[string][]string{"common": {"nocomments"}, "go": {"golangci-lint"}, "typescript": {"eslint"}}, project.ToolSelection)
	require.Len(t, project.GateRules, 2)
	assert.Equal(t, "code_quality", project.GateRules[0].Subtype)
	assert.Equal(t, "count_by_severity", project.GateRules[0].Strategy)
	assert.Equal(t, map[string]float64{"maxError": 1, "maxWarning": 0, "maxNote": 0}, project.GateRules[0].Thresholds)
	assert.Equal(t, "coverage", project.GateRules[1].Subtype)
	require.NotNil(t, project.GateRules[1].MinDelta)
	assert.InDelta(t, -1.5, *project.GateRules[1].MinDelta, 0)
}

func TestLoadingDoesNotRegisterAnything(t *testing.T) {
	handler, register := loadHandler(t)
	query, err := loaddeclaration.NewQuery(t.TempDir(), loaddeclaration.WithConfigPath(writeConfig(t, "name: my-monorepo\nprojects:\n  - name: backend\n    pattern: //backend/...\n")))
	require.NoError(t, err)

	first, err := handler.Execute(context.Background(), query)
	require.NoError(t, err)
	second, err := handler.Execute(context.Background(), query)
	require.NoError(t, err)

	assert.Empty(t, first.View.Projects[0].ID)
	cmd, err := registerdeclared.NewCommand(first)
	require.NoError(t, err)
	_, err = register.Execute(context.Background(), cmd)
	require.NoError(t, err)
	cmd, err = registerdeclared.NewCommand(second)
	require.NoError(t, err)
	_, err = register.Execute(context.Background(), cmd)
	require.Error(t, err, "the same key cannot be registered twice")
}

func TestRegisteringTheLoadedProjectsGivesTheViewTheirIdentity(t *testing.T) {
	handler, register := loadHandler(t)
	query, err := loaddeclaration.NewQuery(t.TempDir(), loaddeclaration.WithConfigPath(writeConfig(t, "name: my-monorepo\nprojects:\n  - name: backend\n    pattern: //backend/...\n  - name: web\n    pattern: //web/...\n")))
	require.NoError(t, err)
	loaded, err := handler.Execute(context.Background(), query)
	require.NoError(t, err)
	cmd, err := registerdeclared.NewCommand(loaded)
	require.NoError(t, err)

	registered, err := register.Execute(context.Background(), cmd)

	require.NoError(t, err)
	require.Len(t, registered.View.Projects, 2)
	assert.NotEmpty(t, registered.View.Projects[0].ID)
	assert.NotEmpty(t, registered.View.Projects[1].ID)
	assert.NotEqual(t, registered.View.Projects[0].ID, registered.View.Projects[1].ID)
	assert.Equal(t, "backend", registered.View.Projects[0].Key)
}

func TestLoadingRefusesWhatTheProjectContextRefusesWithTheProjectItBelongsTo(t *testing.T) {
	tests := []struct {
		name    string
		project string
		message string
	}{
		{name: "negative threshold", project: "    quality_gate:\n      findings:\n        max_error: -3\n", message: `projects[1] "web": `},
		{name: "coverage above one hundred", project: "    quality_gate:\n      coverage:\n        min: 150\n", message: `projects[1] "web": `},
		{name: "empty license list", project: "    quality_gate:\n      license:\n        forbidden: []\n", message: `projects[1] "web": `},
		{name: "negative violations", project: "    quality_gate:\n      architecture_violations:\n        max: -1\n", message: `projects[1] "web": `},
		{name: "fractional max error", project: "    quality_gate:\n      findings:\n        max_error: 1.5\n", message: `projects[1] "web": findings: limit max_error: invalid gate policy rule: threshold "max_error" must be a whole number between 0 and 2147483647`},
		{name: "fractional max warning", project: "    quality_gate:\n      findings:\n        max_warning: 0.9\n", message: `projects[1] "web": findings: limit max_warning: invalid gate policy rule: threshold "max_warning" must be a whole number`},
		{name: "fractional min resolved", project: "    quality_gate:\n      findings:\n        min_resolved: 2.7\n", message: `projects[1] "web": findings: limit min_resolved: invalid gate policy rule: threshold "min_resolved" must be a whole number`},
		{name: "fractional violations", project: "    quality_gate:\n      architecture_violations:\n        max: 1.9\n", message: `projects[1] "web": architecture_violations: limit max: invalid gate policy rule: threshold "max" must be a whole number`},
		{name: "negative min resolved", project: "    quality_gate:\n      findings:\n        min_resolved: -1\n", message: `projects[1] "web": `},
		{name: "min resolved above what the server holds", project: "    quality_gate:\n      findings:\n        min_resolved: 2147483648\n", message: `projects[1] "web": `},
		{name: "min resolved of violations above what the server holds", project: "    quality_gate:\n      architecture_violations:\n        max: 0\n        min_resolved: 2147483648\n", message: `projects[1] "web": `},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := load(t, "name: my-monorepo\nprojects:\n  - name: core\n    pattern: //core/...\n  - name: web\n    pattern: //web/...\n"+testCase.project)

			require.Error(t, err)
			assert.Contains(t, err.Error(), "load workspace: parse gavel config: "+testCase.message)
		})
	}
}

func TestLoadingRefusesWithTheWordsOfTheFile(t *testing.T) {
	const head = "name: my-monorepo\n"
	const prefix = "load the declared projects: load workspace: parse gavel config: "
	tests := []struct {
		name string
		data string
		want string
	}{
		{name: "blank branch", data: head + "default_branch: \"  \"\nprojects:\n  - name: backend\n    pattern: //backend/...\n  - name: web\n    pattern: //web/...\n", want: "default_branch: must not be empty"},
		{name: "bad branch", data: head + "default_branch: \"bad branch\"\nprojects:\n  - name: backend\n    pattern: //backend/...\n", want: `default_branch: invalid project: "bad branch" is not a valid branch name`},
		{name: "name without key", data: head + "projects:\n  - name: \"!!!\"\n    pattern: //backend/...\n", want: `projects[0] "!!!": name: needs at least one letter from a to z or a digit`},
		{name: "blank name", data: head + "projects:\n  - name: \"\"\n    pattern: //backend/...\n", want: `projects[0] "": name: must not be empty`},
		{name: "blank language", data: head + "projects:\n  - name: backend\n    pattern: //backend/...\n    tooling:\n      \"  \": [x]\n", want: `projects[0] "backend": tooling: invalid language: must not be empty`},
		{name: "gate of the second project", data: head + "projects:\n  - name: a\n    pattern: //a/...\n  - name: b\n    pattern: //b/...\n    quality_gate:\n      coverage:\n        min: 150\n", want: `projects[1] "b": coverage: invalid gate policy rule: threshold "min" must be between 0 and 100`},
		{name: "coverage without min", data: head + "projects:\n  - name: backend\n    pattern: //backend/...\n    quality_gate:\n      coverage: {}\n", want: `projects[0] "backend": coverage: invalid gate policy rule: threshold "min" is required`},
		{name: "coverage with only its delta", data: head + "projects:\n  - name: backend\n    pattern: //backend/...\n    quality_gate:\n      coverage: {min_delta: 0}\n", want: `projects[0] "backend": coverage: invalid gate policy rule: threshold "min" is required`},
		{name: "coverage with nothing under it", data: head + "projects:\n  - name: backend\n    pattern: //backend/...\n    quality_gate:\n      coverage:\n", want: `projects[0] "backend": coverage: invalid gate policy rule: threshold "min" is required`},
		{name: "new code coverage without min", data: head + "projects:\n  - name: backend\n    pattern: //backend/...\n    quality_gate:\n      new_code_coverage: {}\n", want: `projects[0] "backend": new_code_coverage: invalid gate policy rule: threshold "min" is required`},
		{name: "new code coverage with nothing under it", data: head + "projects:\n  - name: backend\n    pattern: //backend/...\n    quality_gate:\n      new_code_coverage:\n", want: `projects[0] "backend": new_code_coverage: invalid gate policy rule: threshold "min" is required`},
		{name: "violations without max", data: head + "projects:\n  - name: backend\n    pattern: //backend/...\n    quality_gate:\n      architecture_violations: {min_resolved: 1}\n", want: `projects[0] "backend": architecture_violations: invalid gate policy rule: threshold "max" is required`},
		{name: "violations with nothing under it", data: head + "projects:\n  - name: backend\n    pattern: //backend/...\n    quality_gate:\n      architecture_violations:\n", want: `projects[0] "backend": architecture_violations: invalid gate policy rule: threshold "max" is required`},
		{name: "license with nothing under it", data: head + "projects:\n  - name: backend\n    pattern: //backend/...\n    quality_gate:\n      license:\n", want: `projects[0] "backend": license: invalid gate policy rule: forbidden list must not be empty`},
		{name: "gate with nothing under it", data: head + "projects:\n  - name: backend\n    pattern: //backend/...\n    quality_gate:\n", want: `projects[0] "backend": quality_gate: has no rules: list the rules of the gate or remove quality_gate`},
		{name: "gate that is an empty map", data: head + "projects:\n  - name: backend\n    pattern: //backend/...\n    quality_gate: {}\n", want: `projects[0] "backend": quality_gate: has no rules: list the rules of the gate or remove quality_gate`},
		{name: "second rule of a gate", data: head + "projects:\n  - name: a\n    pattern: //a/...\n    quality_gate:\n      coverage:\n        min: 80\n      license:\n        forbidden: []\n", want: `projects[0] "a": license: invalid gate policy rule: forbidden list must not be empty`},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := load(t, testCase.data)

			require.Error(t, err)
			assert.Equal(t, prefix+testCase.want, err.Error())
		})
	}
}

func TestLoadingWithAFilterStillRefusesABrokenProjectThatIsNotTheFilteredOne(t *testing.T) {
	data := "name: my-monorepo\nprojects:\n  - name: core\n    pattern: //core/...\n  - name: web\n    pattern: //web/...\n    quality_gate:\n      coverage:\n        min: 150\n"

	_, err := load(t, data, loaddeclaration.WithProjectFilter("core"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), `projects[1] "web"`)
}

func TestLoadingFindingsWithNothingUnderItIsZeroToleranceLikeAnEmptyMap(t *testing.T) {
	const head = "name: my-monorepo\nprojects:\n  - name: backend\n    pattern: //backend/...\n    quality_gate:\n"

	for name, written := range map[string]string{"nothing": "      findings:\n", "empty map": "      findings: {}\n"} {
		t.Run(name, func(t *testing.T) {
			result, err := load(t, head+written)

			require.NoError(t, err)
			rules := result.View.Projects[0].GateRules
			require.Len(t, rules, 1)
			assert.Equal(t, "code_quality", rules[0].Subtype)
			assert.Equal(t, "zero_tolerance", rules[0].Strategy)
		})
	}
}

func TestLoadingKeepsAMinimumOfZeroThatWasWritten(t *testing.T) {
	const head = "name: my-monorepo\nprojects:\n  - name: backend\n    pattern: //backend/...\n    quality_gate:\n"

	result, err := load(t, head+"      coverage: {min: 0}\n      new_code_coverage: {min: 0}\n      architecture_violations: {max: 0}\n")

	require.NoError(t, err)
	rules := result.View.Projects[0].GateRules
	require.Len(t, rules, 3)
	assert.Equal(t, map[string]float64{"min": 0}, rules[0].Thresholds)
	assert.Equal(t, map[string]float64{"min": 0}, rules[1].Thresholds)
	assert.Equal(t, map[string]float64{"max": 0}, rules[2].Thresholds)
}

func TestLoadingShouldRejectAToolThatTheCatalogDoesNotKnow(t *testing.T) {
	cases := map[string]struct {
		tooling string
		message string
	}{
		"a misspelled tool":                 {"{go: [golangci-lnt]}", `tooling: language "go": unknown tool "golangci-lnt" (known: golangci-lint, archtest, dddcheck)`},
		"a tool of another language":        {"{go: [golangci-lint, pmd]}", `tooling: language "go": unknown tool "pmd" (known: golangci-lint, archtest, dddcheck)`},
		"a common tool that does not exist": {"{common: [nocommnts]}", `tooling: language "common": unknown tool "nocommnts" (known: nocomments)`},
		"a language without tools":          {"{kotlin: [detekt]}", `tooling: language "kotlin": unknown tool "detekt" (no tools are known for this language)`},
	}
	for name, scenario := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := load(t, "name: my-monorepo\nprojects:\n  - name: backend\n    pattern: //backend/...\n    tooling: "+scenario.tooling+"\n")

			require.ErrorIs(t, err, loaddeclaration.ErrInvalidDeclaration)
			assert.Contains(t, err.Error(), `projects[0] "backend": `+scenario.message)
		})
	}
}
