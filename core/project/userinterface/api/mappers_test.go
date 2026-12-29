package api_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/wire"
	projectgetbykey "github.com/usegavel/gavel/core/project/application/getbykey"
	project "github.com/usegavel/gavel/core/project/userinterface/api"
)

func TestProjectDetailFromView_NilLanguagesSerializesAsEmptyArray(t *testing.T) {
	view := &projectgetbykey.ProjectDetail{
		ID:            "00000000-0000-0000-0000-000000000001",
		Key:           "core",
		Name:          "Core",
		DefaultBranch: "main",
		Languages:     nil,
	}

	detail := project.ProjectDetailFromView(view)

	data, err := json.Marshal(detail)
	require.NoError(t, err)

	var raw map[string]any
	require.NoError(t, json.Unmarshal(data, &raw))

	langs, ok := raw["languages"]
	require.True(t, ok, "languages field must be present")
	assert.NotNil(t, langs, "languages must not serialize as null")

	arr, ok := langs.([]any)
	require.True(t, ok, "languages must be an array")
	assert.Empty(t, arr, "languages must be empty when input is nil")
}

func TestProjectDetailFromViewSaysWhichBranchItIsAboutOnlyWhenItIsNotTheFollowedOne(t *testing.T) {
	former := project.ProjectDetailFromView(&projectgetbykey.ProjectDetail{ID: "00000000-0000-0000-0000-000000000001", DefaultBranch: "main", AnalysedBranch: "master"})
	followed := project.ProjectDetailFromView(&projectgetbykey.ProjectDetail{ID: "00000000-0000-0000-0000-000000000001", DefaultBranch: "main"})

	require.NotNil(t, former.AnalysedBranch)
	assert.Equal(t, "master", *former.AnalysedBranch)
	assert.Nil(t, followed.AnalysedBranch)
}

func TestProjectDetailFromViewPublishesTheStrategyOfEveryRule(t *testing.T) {
	resolved := 2
	delta := -0.5
	view := &projectgetbykey.ProjectDetail{
		ID: "00000000-0000-0000-0000-000000000001",
		QualityGateRules: []projectgetbykey.QualityGateRuleView{
			{Subtype: "code_quality", StrategyType: "zero_tolerance", MinResolved: &resolved},
			{Subtype: "code_quality", StrategyType: "count_by_severity", Thresholds: map[string]float64{"maxError": 1, "maxWarning": 2, "maxNote": 3}},
			{Subtype: "coverage", StrategyType: "min_percentage", Thresholds: map[string]float64{"min": 80.5}, MinDelta: &delta},
			{Subtype: "license", StrategyType: "forbidden_list", Forbidden: []string{"GPL-3.0"}},
			{Subtype: "architecture", StrategyType: "max_violations", Thresholds: map[string]float64{"max": 4}},
			{Subtype: "new_code_coverage", StrategyType: "min_new_code_coverage", Thresholds: map[string]float64{"min": 70}},
		},
	}

	rules := project.ProjectDetailFromView(view).QualityGateRules

	require.Len(t, rules, 6)
	assert.Equal(t, gen.QualityGateStrategyType("zero_tolerance"), rules[0].Strategy.Type)
	require.NotNil(t, rules[0].MinResolved)
	assert.Equal(t, int32(2), *rules[0].MinResolved)
	require.NotNil(t, rules[1].Strategy.CountBySeverity)
	assert.Equal(t, gen.CountBySeverityStrategy{MaxError: wire.Of(int32(1)), MaxWarning: wire.Of(int32(2)), MaxNote: wire.Of(int32(3))}, *rules[1].Strategy.CountBySeverity)
	require.NotNil(t, rules[2].Strategy.MinPercentage)
	min, _ := rules[2].Strategy.MinPercentage.Min.Get()
	assert.InDelta(t, 80.5, min, 0.0001)
	require.NotNil(t, rules[2].MinDelta)
	assert.InDelta(t, -0.5, *rules[2].MinDelta, 0.0001)
	require.NotNil(t, rules[3].Strategy.ForbiddenList)
	assert.Equal(t, []string{"GPL-3.0"}, rules[3].Strategy.ForbiddenList.Forbidden)
	require.NotNil(t, rules[4].Strategy.MaxViolations)
	max, _ := rules[4].Strategy.MaxViolations.Max.Get()
	assert.Equal(t, int32(4), max)
	require.NotNil(t, rules[5].Strategy.MinNewCodeCoverage)
	newMin, _ := rules[5].Strategy.MinNewCodeCoverage.Min.Get()
	assert.InDelta(t, 70, newMin, 0.0001)
	assert.Equal(t, "zero_tolerance", rules[0].StrategyType)
}

func TestProjectDetailFromViewSaysWhetherTheGateWasDecided(t *testing.T) {
	decided := project.ProjectDetailFromView(&projectgetbykey.ProjectDetail{ID: "00000000-0000-0000-0000-000000000001", QualityGateDecided: true})
	undecided := project.ProjectDetailFromView(&projectgetbykey.ProjectDetail{ID: "00000000-0000-0000-0000-000000000001"})

	assert.True(t, decided.QualityGateDecided)
	assert.False(t, undecided.QualityGateDecided)
	assert.Empty(t, decided.QualityGateRules)
}
