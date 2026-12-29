package analysisplan_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/analysisplan"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func planBridge(t *testing.T, name string) analysisplan.Bridge {
	t.Helper()
	bridge, err := analysisplan.NewBridge(name, "//tools/lint:"+name+".bzl%"+name, "."+name+".sarif", nil)
	require.NoError(t, err)
	return bridge
}

func pattern(t *testing.T, value string) valueobjects.TargetPattern {
	t.Helper()
	parsed, err := valueobjects.NewTargetPattern(value)
	require.NoError(t, err)
	return parsed
}

func coreScope(t *testing.T) valueobjects.Scope {
	t.Helper()
	scope, err := valueobjects.NewScope(pattern(t, "//core/..."), []valueobjects.TargetPattern{pattern(t, "//core/gen/...")})
	require.NoError(t, err)
	return scope
}

func TestNewPlanKeepsEveryPart(t *testing.T) {
	selection := map[string][]string{"go": {"golangci-lint"}}

	plan, err := analysisplan.NewPlan(coreScope(t), selection, []analysisplan.Bridge{planBridge(t, "shellcheck")}, analysisplan.CoverageOptions{})

	require.NoError(t, err)
	assert.Equal(t, "//core/...", plan.Scope().Pattern().String())
	require.Len(t, plan.Scope().Excludes(), 1)
	assert.Equal(t, selection, plan.Selection())
	require.Len(t, plan.Bridges(), 1)
	assert.Equal(t, "shellcheck", plan.Bridges()[0].Name())
}

func TestZeroPlanIsEmpty(t *testing.T) {
	plan := analysisplan.Plan{}

	assert.Empty(t, plan.Selection())
	assert.Empty(t, plan.Bridges())
	assert.True(t, plan.Scope().Pattern().IsZero())
}

func TestPlanWithoutSelectionAnswersNilAndWithAnEmptyOneAnswersEmpty(t *testing.T) {
	without, err := analysisplan.NewPlan(coreScope(t), nil, nil, analysisplan.CoverageOptions{})
	require.NoError(t, err)
	empty, err := analysisplan.NewPlan(coreScope(t), map[string][]string{}, nil, analysisplan.CoverageOptions{})
	require.NoError(t, err)

	assert.Nil(t, without.Selection())
	assert.NotNil(t, empty.Selection())
}

func TestNewPlanRejectsDuplicateBridgeNames(t *testing.T) {
	_, err := analysisplan.NewPlan(coreScope(t), nil, []analysisplan.Bridge{planBridge(t, "shellcheck"), planBridge(t, "shellcheck")}, analysisplan.CoverageOptions{})

	require.Error(t, err)
	require.ErrorIs(t, err, analysisplan.ErrInvalidBridge)
	assert.Contains(t, err.Error(), `duplicate bridge name "shellcheck"`)
}

func TestNewPlanRejectsBridgeClashingWithSelectedTool(t *testing.T) {
	_, err := analysisplan.NewPlan(coreScope(t), map[string][]string{"go": {"golangci-lint"}}, []analysisplan.Bridge{planBridge(t, "golangci-lint")}, analysisplan.CoverageOptions{})

	require.Error(t, err)
	require.ErrorIs(t, err, analysisplan.ErrInvalidBridge)
	assert.Contains(t, err.Error(), `bridge name "golangci-lint" clashes with the catalog tool of the same name in this project's tooling`)
}

func TestPlanCopiesInputsOnTheWayIn(t *testing.T) {
	selection := map[string][]string{"go": {"golangci-lint"}}
	bridges := []analysisplan.Bridge{planBridge(t, "shellcheck")}
	plan, err := analysisplan.NewPlan(coreScope(t), selection, bridges, analysisplan.CoverageOptions{})
	require.NoError(t, err)

	selection["go"][0] = "tampered"
	selection["java"] = []string{"pmd"}
	bridges[0] = planBridge(t, "tampered")

	assert.Equal(t, map[string][]string{"go": {"golangci-lint"}}, plan.Selection())
	assert.Equal(t, "shellcheck", plan.Bridges()[0].Name())
}

func TestPlanCopiesOutputsOnTheWayOut(t *testing.T) {
	plan, err := analysisplan.NewPlan(coreScope(t), map[string][]string{"go": {"golangci-lint"}}, []analysisplan.Bridge{planBridge(t, "shellcheck")}, analysisplan.CoverageOptions{})
	require.NoError(t, err)

	plan.Selection()["go"][0] = "tampered"
	plan.Bridges()[0] = planBridge(t, "tampered")

	assert.Equal(t, map[string][]string{"go": {"golangci-lint"}}, plan.Selection())
	assert.Equal(t, "shellcheck", plan.Bridges()[0].Name())
}

func TestToolsNeedingTheArchitectureFile(t *testing.T) {
	tests := []struct {
		name      string
		selection map[string][]string
		want      []string
	}{
		{"withoutToolingNone", nil, nil},
		{"aLinterAloneNeedsNoFile", map[string][]string{"go": {"golangci-lint"}}, nil},
		{"archtestOfALanguage", map[string][]string{"go": {"golangci-lint", "archtest"}}, []string{"archtest"}},
		{"theDDDCheckerReadsTheFileToo", map[string][]string{"go": {"dddcheck"}}, []string{"dddcheck"}},
		{"sortedAndWithoutRepeats", map[string][]string{"go": {"dddcheck", "archtest"}, "java": {"pmd", "archtest"}}, []string{"archtest", "dddcheck"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan, err := analysisplan.NewPlan(coreScope(t), tt.selection, nil, analysisplan.CoverageOptions{})
			require.NoError(t, err)

			assert.Equal(t, tt.want, plan.ToolsNeedingArchitectureFile())
		})
	}
}

func TestToolReadsArchitectureFile(t *testing.T) {
	assert.True(t, analysisplan.Tool("archtest").ReadsArchitectureFile())
	assert.True(t, analysisplan.Tool("dddcheck").ReadsArchitectureFile())
	assert.False(t, analysisplan.Tool("golangci-lint").ReadsArchitectureFile())
}

func TestArchitectureToolIsTheNameOfTheCatalogTool(t *testing.T) {
	assert.Equal(t, "archtest", analysisplan.ArchitectureTool)
}

func TestToolsReadingArchitectureFileKeepsOnlyThoseThatReadItSortedWithoutRepeats(t *testing.T) {
	assert.Nil(t, analysisplan.Tools(nil).ReadingArchitectureFile())
	assert.Nil(t, analysisplan.Tools([]string{"golangci-lint", "pmd"}).ReadingArchitectureFile())
	assert.Equal(t, []string{"archtest", "dddcheck"}, analysisplan.Tools([]string{"dddcheck", "golangci-lint", "archtest", "dddcheck"}).ReadingArchitectureFile())
}

func TestNewPlanRejectsALanguageThatListsNoTool(t *testing.T) {
	for name, selection := range map[string]map[string][]string{
		"an empty list": {"go": {"golangci-lint"}, "kotlin": {}},
		"no list":       {"kotlin": nil},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := analysisplan.NewPlan(coreScope(t), selection, nil, analysisplan.CoverageOptions{})

			require.Error(t, err)
			var withoutTools analysisplan.LanguageWithoutToolsError
			require.ErrorAs(t, err, &withoutTools)
			assert.Equal(t, `language "kotlin" must list at least one tool`, err.Error())
			assert.Equal(t, failure.Validation, failure.Of(err))
		})
	}
}

func TestNewPlan_AToolListedTwiceInALanguageIsRefused(t *testing.T) {
	selection := map[string][]string{"go": {"golangci-lint", "archtest", "golangci-lint"}}

	_, err := analysisplan.NewPlan(coreScope(t), selection, nil, analysisplan.CoverageOptions{})

	require.ErrorIs(t, err, analysisplan.ErrInvalidPlan)
	assert.Contains(t, err.Error(), `language "go" lists the tool "golangci-lint" more than once`)
	assert.Equal(t, failure.Validation, failure.Of(err))
}
