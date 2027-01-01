package api_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	casefileget "github.com/usegavel/gavel/core/casefile/application/get"
	"github.com/usegavel/gavel/core/casefile/application/latestverdicts"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
)

func conditionsOfRuling(t *testing.T, rulings []gen.Ruling, subtype string) []gen.RulingCondition {
	t.Helper()
	for _, ruling := range rulings {
		if ruling.Subtype == subtype {
			if ruling.Conditions == nil {
				return nil
			}
			return *ruling.Conditions
		}
	}
	require.Failf(t, "no ruling", "no ruling of %s", subtype)
	return nil
}

func TestTheDetailOfACaseFilePublishesTheFiguresOfEachRule(t *testing.T) {
	detail := testCaseFileDetail()
	detail.Rulings = []casefileget.RulingView{
		{Subtype: "coverage", Passed: true, State: "passed", Conditions: []latestverdicts.Condition{
			{Name: "coverage", Operator: "at_least", Measured: 81.2, Limit: 80, Unit: "percent", Passed: true},
		}},
		{Subtype: "code_quality", Passed: true, State: "passed"},
	}
	handler := newQueryHandler(&fakeListFinder{}, &fakeGetFinder{detail: detail}, &fakeFindingFinder{}, &fakeProjectIDs{})

	resp, err := handler.GetCaseFile(authContext(), gen.GetCaseFileRequestObject{Id: httpx.ParseUUIDOrZero("22222222-2222-2222-2222-222222222222")})

	require.NoError(t, err)
	published := resp.(gen.GetCaseFile200JSONResponse)
	assert.Equal(t, []gen.RulingCondition{
		{Name: "coverage", Operator: gen.AtLeast, Measured: 81.2, Limit: 80, Unit: gen.Percent, Passed: true},
	}, conditionsOfRuling(t, published.Rulings, "coverage"))
	assert.Nil(t, conditionsOfRuling(t, published.Rulings, "code_quality"), "a rule stored without figures invents none")
}

func TestTheAnswerOfTheJudgingPublishesTheSameFiguresAsTheStoredRun(t *testing.T) {
	handler, _, projects := newMutationHandler(t)
	project := saveProjectWithGate(t, projects, gateOf(t,
		ruleOf(t, "coverage", gatepolicy.StrategyMinPercentage, gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 80)),
		ruleOf(t, "code_quality", gatepolicy.StrategyCountBySeverity,
			gatepolicy.WithThreshold(gatepolicy.ThresholdMaxError, 0), gatepolicy.WithThreshold(gatepolicy.ThresholdMaxWarning, 3), gatepolicy.WithThreshold(gatepolicy.ThresholdMaxNote, 9)),
	))
	findings := evidencedto.Evidence{Subtype: "code_quality", Source: "golangci-lint", CollectedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Findings: []evidencedto.Finding{}}

	rulings := finalizedRulings(t, handler, project.ID().String(), []evidencedto.Evidence{findings, coverageEvidence(812, 1000)})

	assert.Equal(t, []gen.RulingCondition{
		{Name: "coverage", Operator: gen.AtLeast, Measured: 81.2, Limit: 80, Unit: gen.Percent, Passed: true},
	}, conditionsOfRuling(t, rulings, "coverage"))
	assert.Equal(t, []gen.RulingCondition{
		{Name: "errors", Operator: gen.AtMost, Measured: 0, Limit: 0, Unit: gen.Count, Passed: true},
		{Name: "warnings", Operator: gen.AtMost, Measured: 0, Limit: 3, Unit: gen.Count, Passed: true},
		{Name: "notes", Operator: gen.AtMost, Measured: 0, Limit: 9, Unit: gen.Count, Passed: true},
	}, conditionsOfRuling(t, rulings, "code_quality"))
}
