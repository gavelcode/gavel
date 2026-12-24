package api_test

import (
	"context"
	"encoding/json"
	"path"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	"github.com/usegavel/gavel/core/casefile/application/measurenewcode"
	"github.com/usegavel/gavel/core/casefile/application/recordbaseline"
	"github.com/usegavel/gavel/core/casefile/application/submit"
	"github.com/usegavel/gavel/core/casefile/application/targetscope"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/infrastructure/gavelserver"
	memcf "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
	"github.com/usegavel/gavel/core/project/domain/aggregates"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	memproject "github.com/usegavel/gavel/core/project/infrastructure/memory"
	"github.com/usegavel/gavel/core/project/projecttest"
)

type judgedRuling struct {
	Passed bool
	Detail string
}

type judged struct {
	Outcome string
	Rulings map[string]judgedRuling
}

func gateOf(t *testing.T, rules ...gatepolicy.Rule) gatepolicy.Policy {
	t.Helper()
	gate, err := gatepolicy.NewPolicy(rules)
	require.NoError(t, err)
	return gate
}

func ruleOf(t *testing.T, subtype, strategy string, opts ...gatepolicy.RuleOption) gatepolicy.Rule {
	t.Helper()
	rule, err := gatepolicy.NewRule(subtype, strategy, opts...)
	require.NoError(t, err)
	return rule
}

func judgeLocally(t *testing.T, gate gatepolicy.Policy, evidences []evidencedto.Evidence, reported finalize.Reported) judged {
	t.Helper()
	cfRepo := memcf.NewCaseFileRepository()
	projects := memproject.NewProjectRepository()
	baselines := casefiletest.NewBaselines()
	project, err := aggregates.NewProject(tenant.LocalTenantID, projecttest.Key(t, "core"), projecttest.Name(t, "Core"), projecttest.TargetPattern(t, "//core/..."), projecttest.Moment)
	require.NoError(t, err)
	project.EnforceGate(gate, time.Now().UTC())
	require.NoError(t, projects.Save(context.Background(), project))
	policies := judgingPolicies(projects)
	submitter := submit.NewHandler(
		createcasefile.NewHandler(cfRepo, policies),
		ingestevidence.NewHandler(cfRepo, ingestevidence.DiscardedFileCoverage{}),
		finalize.NewHandler(cfRepo, policies, baselines, recordbaseline.NewHandler(cfRepo, policies, baselines)),
	)
	command, err := submit.NewCommand(tenant.LocalTenantID.String(), project.ID().String(), "abc123", "main", evidences, reported, nil, false, true, time.Now().UTC())
	require.NoError(t, err)

	result, err := submitter.Execute(context.Background(), command.WithoutBaselineUpdate(true))

	require.NoError(t, err)
	summary := judged{Outcome: result.Verdict.Outcome, Rulings: map[string]judgedRuling{}}
	for _, ruling := range result.Verdict.Rulings {
		summary.Rulings[ruling.Subtype] = judgedRuling{Passed: ruling.Passed, Detail: ruling.Detail}
	}
	return summary
}

func judgeOnTheServer(t *testing.T, gate gatepolicy.Policy, evidences []evidencedto.Evidence, tests gen.FinalizeCaseFileRequestTests) judged {
	t.Helper()
	handler, _, projects := newMutationHandler(t)
	tenantID, err := tenant.ParseTenantID(testTenant)
	require.NoError(t, err)
	project, err := aggregates.NewProject(tenantID, projecttest.Key(t, "core"), projecttest.Name(t, "Core"), projecttest.TargetPattern(t, "//core/..."), projecttest.Moment)
	require.NoError(t, err)
	project.EnforceGate(gate, time.Now().UTC())
	require.NoError(t, projects.Save(context.Background(), project))
	caseFileID := createCaseFileViaHandler(t, handler, project.ID().String())

	for _, evidence := range evidences {
		encoded, err := json.Marshal(gavelserver.EvidenceToWire(evidence))
		require.NoError(t, err)
		var body gen.IngestEvidenceRequest
		require.NoError(t, json.Unmarshal(encoded, &body))
		resp, err := handler.IngestCaseFileEvidence(authContext(), gen.IngestCaseFileEvidenceRequestObject{Id: httpx.ParseUUIDOrZero(caseFileID), Body: &body})
		require.NoError(t, err)
		require.IsType(t, gen.IngestCaseFileEvidence201JSONResponse{}, resp)
	}
	resp, err := handler.FinalizeCaseFile(authContext(), gen.FinalizeCaseFileRequestObject{
		Id:   httpx.ParseUUIDOrZero(caseFileID),
		Body: &gen.FinalizeCaseFileRequest{Tests: tests},
	})

	require.NoError(t, err)
	finalized, ok := resp.(gen.FinalizeCaseFile200JSONResponse)
	require.True(t, ok, "expected 200, got %T", resp)
	summary := judged{Outcome: string(finalized.Verdict.Outcome), Rulings: map[string]judgedRuling{}}
	for _, ruling := range *finalized.Verdict.Rulings {
		summary.Rulings[ruling.Subtype] = judgedRuling{Passed: ruling.Passed, Detail: ruling.Detail}
	}
	return summary
}

type neverParsed struct{}

func (neverParsed) ParsePerLine([]byte) (map[string]map[int]int, error) {
	return map[string]map[int]int{"core/known/known.go": {1: 1, 2: 1}}, nil
}

type everyLineExecutable struct{}

func (everyLineExecutable) LanguageOf(string) string                       { return "go" }
func (everyLineExecutable) PackageOf(_, file string) (string, bool)        { return path.Dir(file), true }
func (everyLineExecutable) ExecutableLines(_, _ string, lines []int) []int { return lines }

func TestANewFileNobodyMeasuredFailsTheSameLocallyAndOnTheServer(t *testing.T) {
	measured, err := measurenewcode.NewHandler(neverParsed{}, everyLineExecutable{}).Execute(context.Background(), mustQuery(t,
		map[string][]int{"core/refund/refund.go": {1, 2, 3, 4, 5, 6, 7, 8}},
	))
	require.NoError(t, err)
	gate := gateOf(t, ruleOf(t, "new_code_coverage", gatepolicy.StrategyMinNewCodeCoverage, gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 80)))

	local := judgeLocally(t, gate, []evidencedto.Evidence{measured.Evidence}, finalize.Reported{Tests: "passed"})
	server := judgeOnTheServer(t, gate, []evidencedto.Evidence{measured.Evidence}, gen.Passed)

	assert.Equal(t, "fail", local.Outcome)
	assert.Equal(t, local, server)
	assert.Equal(t, "0.0% new code coverage (min 80.0%); not measured: core/refund/refund.go", server.Rulings["new_code_coverage"].Detail)
}

func mustQuery(t *testing.T, changed map[string][]int) measurenewcode.Query {
	t.Helper()
	query, err := measurenewcode.NewQuery([]byte("SF:x\n"), changed, targetscope.New("//core/...", nil), "/ws")
	require.NoError(t, err)
	return query
}

func TestARuleNobodySubmittedEvidenceForFailsTheSameLocallyAndOnTheServer(t *testing.T) {
	gate := gateOf(t,
		ruleOf(t, "code_quality", gatepolicy.StrategyZeroTolerance),
		ruleOf(t, "architecture", gatepolicy.StrategyMaxViolations, gatepolicy.WithThreshold(gatepolicy.ThresholdMax, 0)),
	)
	findings := []evidencedto.Evidence{{
		Subtype:     "code_quality",
		Source:      "golangci-lint",
		CollectedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		Findings:    []evidencedto.Finding{},
	}}

	local := judgeLocally(t, gate, findings, finalize.Reported{Tests: "passed"})
	server := judgeOnTheServer(t, gate, findings, gen.Passed)

	assert.Equal(t, "fail", local.Outcome)
	assert.Equal(t, local, server)
	assert.Equal(t, "no architecture evidence was submitted", server.Rulings["architecture"].Detail)
}
