package api_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/latestverdicts"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
	pleadingfile "github.com/usegavel/gavel/core/pleading/application/file"
	pleadingget "github.com/usegavel/gavel/core/pleading/application/get"
	pleadinglist "github.com/usegavel/gavel/core/pleading/application/list"
	"github.com/usegavel/gavel/core/pleading/infrastructure/casefileverdicts"
	mempleading "github.com/usegavel/gavel/core/pleading/infrastructure/memory"
	pleading "github.com/usegavel/gavel/core/pleading/userinterface/api"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type verdictsOf struct {
	verdicts map[latestverdicts.ProjectCommit]latestverdicts.Verdict
}

func (f verdictsOf) LatestVerdicts(context.Context, tenant.TenantID, []latestverdicts.ProjectCommit, bool) (map[latestverdicts.ProjectCommit]latestverdicts.Verdict, error) {
	return f.verdicts, nil
}

func pageOf(t *testing.T, verdict latestverdicts.Verdict) string {
	t.Helper()
	projectID, err := projectvo.ParseProjectID(testProjectID)
	require.NoError(t, err)
	branch, err := casefilevo.NewBranch("feat/login")
	require.NoError(t, err)
	commit := latestverdicts.ProjectCommit{ProjectID: projectID, CommitSHA: "abc123", Branch: branch}
	resolver := casefileverdicts.New(latestverdicts.NewHandler(verdictsOf{verdicts: map[latestverdicts.ProjectCommit]latestverdicts.Verdict{commit: verdict}}))
	keys := fakeKeys{}
	handler := pleading.New(pleading.Deps{
		ListPleadings: pleadinglist.NewHandler(&fakeListFinder{}, &fakeListFinder{}, resolver, keys, &fakeProjectIDs{}),
		GetPleading:   pleadingget.NewHandler(&fakeGetFinder{detail: testPleadingDetail()}, resolver, keys),
		FilePleading:  pleadingfile.NewHandler(mempleading.NewPleadingRepository(), judgedRuns{judged: true}, &fakeProjectIDs{}),
	})

	resp, err := handler.GetPleading(authContext(), gen.GetPleadingRequestObject{Id: httpx.ParseUUIDOrZero("44444444-4444-4444-4444-444444444444")})
	require.NoError(t, err)
	ok, isOK := resp.(gen.GetPleading200JSONResponse)
	require.True(t, isOK, "expected 200, got %T", resp)
	body, err := json.Marshal(ok)
	require.NoError(t, err)
	return string(body)
}

func TestThePageOfAPleadingShowsEveryRulingAsItDoesToday(t *testing.T) {
	caseFileID := uuid.MustParse("55555555-5555-5555-5555-555555555555").String()
	page := pageOf(t, latestverdicts.Verdict{CaseFileID: caseFileID, Outcome: "fail", JudgedByGate: true, Rulings: []latestverdicts.Ruling{
		{Subtype: "coverage", State: "failed", Detail: "88.0% coverage (min 90.0%)", Conditions: []latestverdicts.Condition{
			{Name: "coverage", Operator: "at_least", Measured: 88, MeasuredText: "88.0%", Limit: 90, LimitText: "90.0%", Unit: "percent", Passed: false},
			{Name: "coverage change", Operator: "at_least", Measured: 1, MeasuredText: "1.0%", Limit: 0, LimitText: "0.0%", Unit: "percent", Passed: true},
		}},
		{Subtype: "code_quality", State: "passed", Conditions: []latestverdicts.Condition{
			{Name: "warnings", Operator: "at_most", Measured: 2, MeasuredText: "2", Limit: 5, LimitText: "5", Unit: "count", Passed: true},
		}},
		{Subtype: "tests", State: "failed", Detail: "tests failed"},
		{Subtype: "tool_execution", State: "incomplete", Detail: "incomplete analysis: 1 of 3 files"},
		{Subtype: "new_code_coverage", State: "not_evaluated"},
	}})

	require.JSONEq(t, `{
		"id": "44444444-4444-4444-4444-444444444444",
		"project_id": "11111111-1111-1111-1111-111111111111",
		"project_key": "core",
		"number": 42,
		"title": "Add login feature",
		"petitioner": "dev@example.com",
		"source_branch": "feat/login",
		"target_branch": "main",
		"commit_sha": "abc123",
		"case_file_id": "55555555-5555-5555-5555-555555555555",
		"created_at": "2026-01-01T00:00:00Z",
		"updated_at": "2026-01-02T00:00:00Z",
		"gate_result": {
			"passed": false,
			"judged_by_gate": true,
			"conditions": [
				{"label": "Coverage", "operator": ">=", "value": "88.0%", "threshold": "90.0%", "state": "failed"},
				{"label": "Coverage change", "operator": ">=", "value": "1.0%", "threshold": "0.0%", "state": "passed"},
				{"label": "Code quality warnings", "operator": "<=", "value": "2", "threshold": "5", "state": "passed"},
				{"label": "Tests", "operator": "", "value": "tests failed", "threshold": "", "state": "failed"},
				{"label": "Tool execution", "operator": "", "value": "incomplete analysis: 1 of 3 files", "threshold": "", "state": "incomplete"},
				{"label": "New code coverage", "operator": "", "value": "", "threshold": "", "state": "not_evaluated"}
			]
		}
	}`, page)
}

func TestThePageOfAPleadingWithAnApprovingVerdictIsPassed(t *testing.T) {
	page := pageOf(t, latestverdicts.Verdict{Outcome: "pass"})

	var decoded struct {
		GateResult struct {
			Passed bool `json:"passed"`
		} `json:"gate_result"`
	}
	require.NoError(t, json.Unmarshal([]byte(page), &decoded))
	require.True(t, decoded.GateResult.Passed)
}

func TestThePageOfAPleadingSaysWhenNoGateJudgedIt(t *testing.T) {
	page := pageOf(t, latestverdicts.Verdict{Outcome: "pass"})

	var decoded struct {
		GateResult struct {
			Passed       bool `json:"passed"`
			JudgedByGate bool `json:"judged_by_gate"`
		} `json:"gate_result"`
	}
	require.NoError(t, json.Unmarshal([]byte(page), &decoded))
	require.True(t, decoded.GateResult.Passed)
	require.False(t, decoded.GateResult.JudgedByGate)
	require.Contains(t, page, `"judged_by_gate":false`)
}
