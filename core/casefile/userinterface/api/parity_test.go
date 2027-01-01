package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/getbaseline"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	"github.com/usegavel/gavel/core/casefile/application/measurenewcode"
	"github.com/usegavel/gavel/core/casefile/application/preparebaseline"
	"github.com/usegavel/gavel/core/casefile/application/recordbaseline"
	"github.com/usegavel/gavel/core/casefile/application/submit"
	"github.com/usegavel/gavel/core/casefile/application/targetscope"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/infrastructure/baselinefinder"
	"github.com/usegavel/gavel/core/casefile/infrastructure/gavelserver"
	memcf "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	casefilev1 "github.com/usegavel/gavel/core/casefile/userinterface/api"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	gavelapi "github.com/usegavel/gavel/core/platform/infrastructure/gavelapi/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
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
	project, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, "core"), projecttest.Name(t, "Core"), projecttest.TargetPattern(t, "//core/..."), projecttest.Moment)
	require.NoError(t, err)
	projecttest.EnforceGate(t, &project, gate, time.Now().UTC())
	require.NoError(t, projects.Save(context.Background(), project))
	policies := judgingPolicies(projects)
	submitter := submit.NewHandler(
		createcasefile.NewHandler(cfRepo, policies, memcf.LocalRegistry{}),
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
	project := saveProjectWithGate(t, projects, gate)
	return runOnTheServer(t, handler, project.ID().String(), "abc123", evidences, tests)
}

func saveProjectWithGate(t *testing.T, projects *memproject.ProjectRepository, gate gatepolicy.Policy) projectagg.Project {
	t.Helper()
	tenantID, err := tenant.ParseTenantID(testTenant)
	require.NoError(t, err)
	project, err := projectagg.NewProject(tenantID, projecttest.Key(t, "core"), projecttest.Name(t, "Core"), projecttest.TargetPattern(t, "//core/..."), projecttest.Moment)
	require.NoError(t, err)
	projecttest.EnforceGate(t, &project, gate, time.Now().UTC())
	require.NoError(t, projects.Save(context.Background(), project))
	return project
}

func runOnTheServer(t *testing.T, handler *casefilev1.Handler, projectID, commitSHA string, evidences []evidencedto.Evidence, tests gen.FinalizeCaseFileRequestTests) judged {
	t.Helper()
	finalized := finalizedOnTheServer(t, handler, projectID, commitSHA, evidences, tests)
	summary := judged{Outcome: string(finalized.Verdict.Outcome), Rulings: map[string]judgedRuling{}}
	for _, ruling := range *finalized.Verdict.Rulings {
		summary.Rulings[ruling.Subtype] = judgedRuling{Passed: ruling.Passed, Detail: ruling.Detail}
	}
	return summary
}

func finalizedRulings(t *testing.T, handler *casefilev1.Handler, projectID string, evidences []evidencedto.Evidence) []gen.Ruling {
	t.Helper()
	return *finalizedOnTheServer(t, handler, projectID, "abc123", evidences, gen.Passed).Verdict.Rulings
}

func finalizedOnTheServer(t *testing.T, handler *casefilev1.Handler, projectID, commitSHA string, evidences []evidencedto.Evidence, tests gen.FinalizeCaseFileRequestTests) gen.FinalizeCaseFile200JSONResponse {
	t.Helper()
	created, err := handler.CreateCaseFile(authContext(), gen.CreateCaseFileRequestObject{
		Body: &gen.CreateCaseFileRequest{ProjectId: httpx.ParseUUIDOrZero(projectID), CommitSha: commitSHA, Branch: "main"},
	})
	require.NoError(t, err)
	opened, ok := created.(gen.CreateCaseFile201JSONResponse)
	require.True(t, ok, "expected 201, got %T", created)
	caseFileID := opened.CaseFileId.String()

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
	return finalized
}

type everyLineExecutable struct{}

func (everyLineExecutable) PackageOf(_, file string) (string, bool) { return path.Dir(file), true }
func (everyLineExecutable) ExecutableLines(_, _ string, lines []int) ([]int, error) {
	return lines, nil
}

func TestANewFileNobodyMeasuredFailsTheSameLocallyAndOnTheServer(t *testing.T) {
	measured, err := measurenewcode.NewHandler(everyLineExecutable{}).Execute(context.Background(), mustQuery(t,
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
	query, err := measurenewcode.NewQuery(map[string]map[int]int{"core/known/known.go": {1: 1, 2: 1}}, changed, targetscope.New(projecttest.TargetPattern(t, "//core/..."), nil), "/ws", nil)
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

type baselineOfTheHandler struct {
	handler  *casefilev1.Handler
	projects *memproject.ProjectRepository
	project  projectagg.Project
}

func (published baselineOfTheHandler) DefaultBranch(ctx context.Context, _ string) (string, error) {
	stored, err := published.projects.FindByID(ctx, published.project.TenantID(), published.project.ID())
	if err != nil {
		return "", fmt.Errorf("read the project: %w", err)
	}
	return stored.DefaultBranch().String(), nil
}

func (published baselineOfTheHandler) FetchBaseline(ctx context.Context, projectKey string) (*preparebaseline.RemoteBaseline, error) {
	resp, err := published.handler.GetProjectBaseline(authContextFrom(ctx), gen.GetProjectBaselineRequestObject{Key: gen.ProjectKey(projectKey), Params: gen.GetProjectBaselineParams{}})
	if err != nil {
		return nil, fmt.Errorf("get the baseline of %s: %w", projectKey, err)
	}
	baseline, ok := resp.(gen.GetProjectBaseline200JSONResponse)
	if !ok {
		return nil, fmt.Errorf("unexpected response %T", resp)
	}
	encoded, err := json.Marshal(baseline)
	if err != nil {
		return nil, fmt.Errorf("encode the baseline of %s: %w", projectKey, err)
	}
	var wire gavelapi.Baseline
	if err := json.Unmarshal(encoded, &wire); err != nil {
		return nil, fmt.Errorf("decode the baseline of %s: %w", projectKey, err)
	}
	remote, err := gavelserver.BaselineFromWire(&wire)
	if err != nil {
		return nil, fmt.Errorf("read the baseline of %s: %w", projectKey, err)
	}
	return remote, nil
}

func coverageEvidence(covered, total int) evidencedto.Evidence {
	return evidencedto.Evidence{
		Subtype:     "coverage",
		Source:      "lcov",
		CollectedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		Coverage:    &evidencedto.Coverage{TotalLines: total, CoveredLines: covered},
	}
}

func TestACoverageThatFellBelowTheBaselineOfTheServerFailsTheSameInALocalRun(t *testing.T) {
	gate := gateOf(t, ruleOf(t, "coverage", gatepolicy.StrategyMinPercentage, gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 0), gatepolicy.WithMinDelta(-5)))
	projects := memproject.NewProjectRepository()
	project := saveProjectWithGate(t, projects, gate)
	cfRepo := memcf.NewCaseFileRepository()
	serverBaselines := memcf.NewBaselineRepository()
	policies := judgingPolicies(projects)
	server := casefilev1.New(casefilev1.Deps{
		CreateCaseFile:   createcasefile.NewHandler(cfRepo, policies, memcf.LocalRegistry{}),
		IngestEvidence:   ingestevidence.NewHandler(cfRepo, ingestevidence.DiscardedFileCoverage{}),
		FinalizeCaseFile: finalize.NewHandler(cfRepo, policies, serverBaselines, recordbaseline.NewHandler(cfRepo, policies, serverBaselines)),
		GetBaseline:      getbaseline.NewHandler(policies, baselinefinder.New(serverBaselines), &fakeProjectIDs{id: project.ID().String()}, memcf.LocalRegistry{}),
		Now:              func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) },
	})
	first := runOnTheServer(t, server, project.ID().String(), "c1", []evidencedto.Evidence{coverageEvidence(80, 100)}, gen.Passed)
	require.Equal(t, "pass", first.Outcome)

	localBaselines := casefiletest.NewBaselines()
	prepare, err := preparebaseline.NewCommand(testTenant, []preparebaseline.ProjectInput{{ID: project.ID().String(), Key: "core", Name: "core", DefaultBranch: "main"}})
	require.NoError(t, err)
	_, err = preparebaseline.NewHandler(localBaselines, preparebaseline.WithFetcher(baselineOfTheHandler{handler: server, projects: projects, project: project})).Execute(context.Background(), prepare)
	require.NoError(t, err)
	localCaseFiles := memcf.NewCaseFileRepository()
	submitter := submit.NewHandler(
		createcasefile.NewHandler(localCaseFiles, policies, memcf.LocalRegistry{}),
		ingestevidence.NewHandler(localCaseFiles, ingestevidence.DiscardedFileCoverage{}),
		finalize.NewHandler(localCaseFiles, policies, localBaselines, recordbaseline.NewHandler(localCaseFiles, policies, localBaselines)),
	)
	fell := []evidencedto.Evidence{coverageEvidence(70, 100)}

	onTheServer := runOnTheServer(t, server, project.ID().String(), "c2", fell, gen.Passed)
	command, err := submit.NewCommand(testTenant, project.ID().String(), "c2", "main", fell, finalize.Reported{Tests: "passed"}, nil, false, false, time.Now().UTC())
	require.NoError(t, err)
	result, err := submitter.Execute(context.Background(), command.WithoutBaselineUpdate(true))
	require.NoError(t, err)
	local := judged{Outcome: result.Verdict.Outcome, Rulings: map[string]judgedRuling{}}
	for _, ruling := range result.Verdict.Rulings {
		local.Rulings[ruling.Subtype] = judgedRuling{Passed: ruling.Passed, Detail: ruling.Detail}
	}

	assert.Equal(t, "fail", onTheServer.Outcome)
	assert.Equal(t, onTheServer, local)
	assert.Contains(t, onTheServer.Rulings["coverage"].Detail, "coverage delta")
}

func TestALocalRunComparesWithTheDefaultBranchOfTheServerWhateverGavelYamlSays(t *testing.T) {
	projects := memproject.NewProjectRepository()
	project := saveProjectWithGate(t, projects, gateOf(t, ruleOf(t, "code_quality", gatepolicy.StrategyCountBySeverity,
		gatepolicy.WithThreshold(gatepolicy.ThresholdMaxError, 1000000),
		gatepolicy.WithThreshold(gatepolicy.ThresholdMaxWarning, 1000000),
		gatepolicy.WithThreshold(gatepolicy.ThresholdMaxNote, 1000000))))
	cfRepo := memcf.NewCaseFileRepository()
	serverBaselines := memcf.NewBaselineRepository()
	policies := judgingPolicies(projects)
	server := casefilev1.New(casefilev1.Deps{
		CreateCaseFile:   createcasefile.NewHandler(cfRepo, policies, memcf.LocalRegistry{}),
		IngestEvidence:   ingestevidence.NewHandler(cfRepo, ingestevidence.DiscardedFileCoverage{}),
		FinalizeCaseFile: finalize.NewHandler(cfRepo, policies, serverBaselines, recordbaseline.NewHandler(cfRepo, policies, serverBaselines)),
		GetBaseline:      getbaseline.NewHandler(policies, baselinefinder.New(serverBaselines), &fakeProjectIDs{id: project.ID().String()}, memcf.LocalRegistry{}),
		Now:              func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) },
	})
	onMain := finalizeOnBranch(t, server, project.ID().String(), "main", "c1", coverageEvidence(60, 100), findingsOn("fp-main"))
	require.Equal(t, gen.Pass, onMain.Verdict.Outcome)
	followBranch(t, projects, project, "develop")
	onDevelop := finalizeOnBranch(t, server, project.ID().String(), "develop", "c2", coverageEvidence(80, 100), findingsOn("fp-develop"))
	require.Equal(t, gen.Pass, onDevelop.Verdict.Outcome)

	localBaselines := casefiletest.NewBaselines()
	prepare, err := preparebaseline.NewCommand(testTenant, []preparebaseline.ProjectInput{{ID: project.ID().String(), Key: "core", Name: "core", DefaultBranch: "main"}})
	require.NoError(t, err)
	_, err = preparebaseline.NewHandler(localBaselines, preparebaseline.WithFetcher(baselineOfTheHandler{handler: server, projects: projects, project: project})).Execute(context.Background(), prepare)
	require.NoError(t, err)

	tenantID, err := tenant.ParseTenantID(testTenant)
	require.NoError(t, err)
	staged := casefiletest.LoadBaseline(t, localBaselines, tenantID, project.ID(), "main")
	assert.Equal(t, []string{"fp-develop"}, staged.Standing().Fingerprints())
	percent, measured := staged.Standing().Coverage().Percent()
	require.True(t, measured)
	assert.InDelta(t, 80, percent, 0.001)
}
