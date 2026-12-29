package judgeworkspace_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	parsefind "github.com/usegavel/gavel/core/casefile/application/parsefindings"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	projectmemory "github.com/usegavel/gavel/core/project/infrastructure/memory"
	"github.com/usegavel/gavel/core/project/projecttest"
)

const (
	testProjectID  = "550e8400-e29b-41d4-a716-446655440000"
	testCaseFileID = "660e8400-e29b-41d4-a716-446655440000"
)

var analysisStart = time.Date(2026, time.June, 1, 10, 30, 0, 0, time.UTC)

var errServerDown = errors.New("server down")

type recordingServer struct {
	mu            sync.Mutex
	calls         []string
	failAt        map[string]error
	judgement     sendtoserver.Judgement
	defaultBranch string
	adopted       []sendtoserver.Gate
	opened        []bool
	scopes        []*sendtoserver.RunScope
	starts        []time.Time
	ingested      []evidencedto.Evidence
	reported      []sendtoserver.Report
	filings       []sendtoserver.PleadingFiling
	asked         []string
	created       []string
}

func newRecordingServer() *recordingServer {
	return &recordingServer{
		failAt:        map[string]error{},
		defaultBranch: "main",
		judgement:     sendtoserver.Judgement{Verdict: sendtoserver.Verdict{Outcome: "pass"}},
	}
}

func (s *recordingServer) record(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, name)
	return s.failAt[name]
}

func (s *recordingServer) FindProject(_ context.Context, key string) (sendtoserver.ProjectInfo, error) {
	s.mu.Lock()
	s.asked = append(s.asked, key)
	s.mu.Unlock()
	return sendtoserver.ProjectInfo{ID: testProjectID, DefaultBranch: s.defaultBranch, HasGate: true}, s.record("find")
}

func (s *recordingServer) CreateProject(_ context.Context, key, name, _, _ string) (sendtoserver.ProjectInfo, error) {
	s.mu.Lock()
	s.created = append(s.created, key+"|"+name)
	s.mu.Unlock()
	return sendtoserver.ProjectInfo{ID: testProjectID}, s.record("create")
}

func (s *recordingServer) AdoptGate(_ context.Context, _ string, gate sendtoserver.Gate) error {
	s.mu.Lock()
	s.adopted = append(s.adopted, gate)
	s.mu.Unlock()
	return s.record("adopt")
}

func (s *recordingServer) OpenCaseFile(_ context.Context, _, _, _ string, startedAt time.Time, fresh bool, scope *sendtoserver.RunScope) (string, error) {
	s.mu.Lock()
	s.starts = append(s.starts, startedAt)
	s.opened = append(s.opened, fresh)
	s.scopes = append(s.scopes, scope)
	s.mu.Unlock()
	return testCaseFileID, s.record("open")
}

func (s *recordingServer) IngestEvidence(_ context.Context, _ string, evidence evidencedto.Evidence) error {
	s.mu.Lock()
	s.ingested = append(s.ingested, evidence)
	s.mu.Unlock()
	return s.record("ingest")
}

func (s *recordingServer) Finalize(_ context.Context, _ string, report sendtoserver.Report) (sendtoserver.Judgement, error) {
	s.mu.Lock()
	s.reported = append(s.reported, report)
	s.mu.Unlock()
	return s.judgement, s.record("finalize")
}

func (s *recordingServer) UploadSource(_ context.Context, _ string, _ []sendtoserver.SourceFile) (sendtoserver.SourceUpload, error) {
	return sendtoserver.SourceUpload{}, s.record("upload")
}

func (s *recordingServer) FilePleading(_ context.Context, filing sendtoserver.PleadingFiling) error {
	s.mu.Lock()
	s.filings = append(s.filings, filing)
	s.mu.Unlock()
	return s.record("pleading")
}

func (s *recordingServer) architecture() []evidencedto.Evidence {
	var found []evidencedto.Evidence
	for _, evidence := range s.ingested {
		if evidence.Subtype == "architecture" {
			found = append(found, evidence)
		}
	}
	return found
}

func withKey(opts judgeworkspace.Options) judgeworkspace.Options {
	opts.ProjectKey = "backend"
	return opts
}

type noSources struct{}

func (noSources) ReadSource(_, _ string) ([]byte, error) {
	return nil, errors.New("no sources")
}

type observed struct {
	bytes.Buffer
	differences []judgeworkspace.DefaultBranchDifference
}

func (o *observed) DefaultBranchDiffers(_ context.Context, _ string, difference judgeworkspace.DefaultBranchDifference) {
	o.differences = append(o.differences, difference)
}

func serverDeps(t *testing.T, server *recordingServer) (judgeworkspace.Deps, *projectmemory.ProjectRepository, *casefiletest.Baselines, *observed) {
	t.Helper()
	deps, projectRepo, baselines := newTestDepsWithBaselines(t)
	logs := &observed{}
	deps.Log = slog.New(slog.NewTextHandler(&logs.Buffer, nil))
	deps.Notices = logs
	deps.Server = sendtoserver.NewHandler(server, noSources{})
	return deps, projectRepo, baselines, logs
}

func newTestProject(t *testing.T, repo *projectmemory.ProjectRepository) projectagg.Project {
	t.Helper()
	project, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//backend/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, repo.Save(context.Background(), project))
	return project
}

func runServer(t *testing.T, server *recordingServer, collected collectevidence.Result, opts judgeworkspace.Options) (judgeworkspace.ProjectResult, *observed, error) {
	t.Helper()
	result, _, logs, err := runServerOver(t, server, collected, opts)
	return result, logs, err
}

func runServerOver(t *testing.T, server *recordingServer, collected collectevidence.Result, opts judgeworkspace.Options) (judgeworkspace.ProjectResult, *casefiletest.Baselines, *observed, error) {
	t.Helper()
	deps, projectRepo, baselines, logs := serverDeps(t, server)
	project := newTestProject(t, projectRepo)
	result, err := judgeworkspace.RunServer(
		context.Background(), deps, "/workspace", collected,
		localTenantID, project.ID().String(), "backend", "abc123", "main",
		analysisStart, withKey(opts),
	)
	if err != nil {
		return result, baselines, logs, fmt.Errorf("run server: %w", err)
	}
	return result, baselines, logs, nil
}

func withMinimalEvidence() collectevidence.Result {
	return collectevidence.Result{Evidences: []evidencedto.Evidence{minimalEvidence()}}
}

func TestRunServer_ReportsTheVerdictOfTheServerNotTheLocalOne(t *testing.T) {
	server := newRecordingServer()
	server.judgement = sendtoserver.Judgement{
		Verdict: sendtoserver.Verdict{
			Outcome: "fail",
			Rulings: []sendtoserver.Ruling{{Subtype: "coverage", Passed: false, Detail: "70.0% (min 80.0%)"}},
		},
	}

	result, _, err := runServer(t, server, withMinimalEvidence(), judgeworkspace.Options{ServerURL: "https://gavel.example"})

	require.NoError(t, err)
	assert.Equal(t, "fail", result.Verdict)
	require.Len(t, result.Rulings, 1)
	assert.Equal(t, "coverage", result.Rulings[0].Subtype)
	assert.False(t, result.Rulings[0].Passed)
	assert.Equal(t, "70.0% (min 80.0%)", result.Rulings[0].Detail)
	assert.Equal(t, judgeworkspace.JudgedByServer, result.JudgedBy)
	assert.Equal(t, "https://gavel.example", result.ServerURL)
	assert.Equal(t, []string{"find", "open", "ingest", "finalize"}, server.calls)
}

func TestRunServer_SendsOneEvidenceForEachToolAndNotOneForEachTarget(t *testing.T) {
	server := newRecordingServer()
	evidences := make([]evidencedto.Evidence, 0, 60)
	for target := range 30 {
		for _, tool := range []string{"golangci-lint", "revive"} {
			evidences = append(evidences, evidencedto.Evidence{
				Subtype: "code_quality", Source: tool, CollectedAt: analysisStart,
				Findings: []evidencedto.Finding{{Tool: tool, RuleID: "r", Severity: "warning", FilePath: "f.go", Line: 1, Message: "m", FingerprintID: tool + string(rune('a'+target))}},
			})
		}
	}

	_, _, err := runServer(t, server, collectevidence.Result{Evidences: evidences}, judgeworkspace.Options{ServerURL: "https://gavel.example"})

	require.NoError(t, err)
	require.Len(t, server.ingested, 2)
	assert.Len(t, server.ingested[0].Findings, 30)
}

func TestRunServer_TellsTheServerWhatTheRunLookedAt(t *testing.T) {
	server := newRecordingServer()

	_, _, err := runServer(t, server, withMinimalEvidence(), judgeworkspace.Options{ServerURL: "https://gavel.example", TargetPattern: "//backend/...", ExcludePatterns: []string{"//backend/legacy/..."}})

	require.NoError(t, err)
	assert.Equal(t, []*sendtoserver.RunScope{{Pattern: "//backend/...", Excludes: []string{"//backend/legacy/..."}}}, server.scopes)
}

func TestRunServer_APassingServerVerdictPassesEvenWhenTheLocalGateWouldFail(t *testing.T) {
	server := newRecordingServer()
	deps, projectRepo, _, _ := serverDeps(t, server)
	project, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//backend/..."), projecttest.Moment)
	require.NoError(t, err)
	projecttest.EnforceGate(t, &project, failingGate(t), time.Now())
	require.NoError(t, projectRepo.Save(context.Background(), project))
	fingerprint := "fp-1"
	collected := collectevidence.Result{
		Evidences:     []evidencedto.Evidence{findingsEvidence(fingerprint)},
		FindingsCount: 1,
	}

	result, err := judgeworkspace.RunServer(context.Background(), deps, "/workspace", collected,
		localTenantID, project.ID().String(), "backend", "abc123", "main", time.Now(), withKey(judgeworkspace.Options{}))

	require.NoError(t, err)
	assert.Equal(t, "pass", result.Verdict)
	assert.Empty(t, result.Rulings)
}

func TestRunServer_KeepsTheDeltaOfTheBaselineComparison(t *testing.T) {
	server := newRecordingServer()
	deps, projectRepo, baselines, _ := serverDeps(t, server)
	project := newTestProject(t, projectRepo)
	casefiletest.SeedBaseline(t, baselines, tenant.LocalTenantID, project.ID(), "main",
		standing.New(casefiletest.KnownFindings([]string{"fp-known", "fp-gone"}), casefiletest.Violations(nil), standing.Unmeasured()))
	baselines.SaveAttempts = map[string]int{}
	collected := collectevidence.Result{
		Evidences:     []evidencedto.Evidence{findingsEvidence("fp-known", "fp-new")},
		FindingsCount: 2,
	}

	result, err := judgeworkspace.RunServer(context.Background(), deps, "/workspace", collected,
		localTenantID, project.ID().String(), "backend", "abc123", "main", time.Now(), withKey(judgeworkspace.Options{}))

	require.NoError(t, err)
	assert.True(t, result.Delta.HasPrevious)
	assert.Equal(t, 1, result.Delta.NewCount)
	assert.Equal(t, 1, result.Delta.ExistingCount)
	assert.Equal(t, 1, result.Delta.FixedCount)
	assert.True(t, result.Delta.NewFingerprints["fp-new"])
}

func TestRunServer_NeverWritesTheBaseline(t *testing.T) {
	server := newRecordingServer()
	deps, projectRepo, baselines, _ := serverDeps(t, server)
	project := newTestProject(t, projectRepo)

	result, err := judgeworkspace.RunServer(context.Background(), deps, "/workspace", withMinimalEvidence(),
		localTenantID, project.ID().String(), "backend", "abc123", "main", time.Now(), withKey(judgeworkspace.Options{}))

	require.NoError(t, err)
	assert.False(t, result.FirstRun)
	assert.Zero(t, savesOf(baselines))
	assert.False(t, casefiletest.HasBaseline(t, baselines, tenant.LocalTenantID, project.ID(), "main"))
}

func savesOf(baselines *casefiletest.Baselines) int {
	total := 0
	for _, attempts := range baselines.SaveAttempts {
		total += attempts
	}
	return total
}

func TestRunServer_FailsWithTheReasonAndNoVerdictWhenTheServerCannotJudge(t *testing.T) {
	for _, step := range []string{"find", "open", "ingest", "finalize"} {
		server := newRecordingServer()
		server.failAt[step] = errServerDown

		result, _, err := runServer(t, server, withMinimalEvidence(), judgeworkspace.Options{ServerURL: "https://gavel.example"})

		require.ErrorIs(t, err, errServerDown, step)
		assert.Contains(t, err.Error(), "https://gavel.example", step)
		assert.Equal(t, judgeworkspace.ProjectResult{}, result, step)
		assert.Empty(t, server.filings, step)
	}
}

func TestRunServer_DoesNotFileThePleadingWhenTheServerCannotJudge(t *testing.T) {
	server := newRecordingServer()
	server.failAt["open"] = errServerDown

	_, _, err := runServer(t, server, withMinimalEvidence(), judgeworkspace.Options{PRNumber: 42})

	require.Error(t, err)
	assert.Empty(t, server.filings)
}

func TestRunServer_FilesPleading(t *testing.T) {
	server := newRecordingServer()

	_, _, err := runServer(t, server, withMinimalEvidence(),
		judgeworkspace.Options{PRNumber: 42, PRTitle: "fix", PRAuthor: "user", PRBranch: "feat/fix", PRTarget: "release"})

	require.NoError(t, err)
	assert.Equal(t, []sendtoserver.PleadingFiling{{
		Project: "backend", Number: 42, Title: "fix", Petitioner: "user",
		SourceBranch: "feat/fix", TargetBranch: "release", CommitSHA: "abc123", RunBranch: "main",
	}}, server.filings)
}

func TestRunServer_FilesThePleadingAgainstTheDefaultBranchOfTheServerWhenNoneIsGiven(t *testing.T) {
	server := newRecordingServer()
	server.defaultBranch = "trunk"

	_, _, err := runServer(t, server, withMinimalEvidence(), judgeworkspace.Options{PRNumber: 42, DefaultBranch: "other"})

	require.NoError(t, err)
	require.Len(t, server.filings, 1)
	assert.Equal(t, "main", server.filings[0].SourceBranch)
	assert.Equal(t, "trunk", server.filings[0].TargetBranch)
}

func TestRunServer_DoesNotFileAPleadingWithoutAPullRequest(t *testing.T) {
	server := newRecordingServer()

	_, _, err := runServer(t, server, withMinimalEvidence(), judgeworkspace.Options{})

	require.NoError(t, err)
	assert.Empty(t, server.filings)
}

func TestRunServer_AServerThatRefusesThePullRequestLeavesTheRunJudgedAndSaysItWasNotFiled(t *testing.T) {
	server := newRecordingServer()
	server.failAt["pleading"] = fmt.Errorf("file pleading: %w", refusalOfTheServerError{status: 403, reason: "this token may not file pull requests: it has only the read scope"})

	result, _, err := runServer(t, server, withMinimalEvidence(), judgeworkspace.Options{PRNumber: 42})

	require.NoError(t, err)
	assert.Equal(t, "pass", result.Verdict)
	assert.Contains(t, codes(result.Notes()), judgeworkspace.NoteNotFiled)
	filed := texts(result.Notes())
	require.Contains(t, filed, "The pull request was not filed: the server refused it (status 403): this token may not file pull requests: it has only the read scope.")
}

type refusalOfTheServerError struct {
	status int
	reason string
}

func (e refusalOfTheServerError) Error() string {
	return fmt.Sprintf("status %d: %s", e.status, e.reason)
}
func (e refusalOfTheServerError) Status() int    { return e.status }
func (e refusalOfTheServerError) Reason() string { return e.reason }

func TestRunServer_ACheckoutWithoutABranchSaysThePullRequestWasNotFiled(t *testing.T) {
	server := newRecordingServer()

	result, _, err := runServerOnBranch(t, server, "HEAD", judgeworkspace.Options{PRNumber: 42, PRTitle: "fix"})

	require.NoError(t, err)
	assert.Contains(t, codes(result.Notes()), judgeworkspace.NoteNotFiled)
}

func TestRunServer_RunLocalError(t *testing.T) {
	server := newRecordingServer()
	deps, _, _, _ := serverDeps(t, server)

	_, err := judgeworkspace.RunServer(
		context.Background(), deps, "/workspace", withMinimalEvidence(),
		localTenantID, "not-a-uuid", "backend", "abc123", "main",
		time.Now(), judgeworkspace.Options{},
	)

	require.Error(t, err)
	assert.Empty(t, server.calls)
}

func TestRunServer_SendsTheCollectedEvidenceAndNothingRaw(t *testing.T) {
	collected := collectevidence.Result{
		Evidences: []evidencedto.Evidence{minimalEvidence(), {Subtype: "coverage", Source: "coverage.lcov", CollectedAt: time.Now().UTC(), Coverage: &evidencedto.Coverage{TotalLines: 10, CoveredLines: 5}}},
		RawSARIF:  []collectevidence.RawFile{{Format: "sarif", Source: "tool.sarif", Data: []byte(`{}`)}},
		RawLCOV:   []byte("SF:a.go\nDA:1,1\nend_of_record\n"),
	}
	server := newRecordingServer()

	_, _, err := runServer(t, server, collected, judgeworkspace.Options{})

	require.NoError(t, err)
	require.Len(t, server.ingested, 2)
	assert.Equal(t, "test.sarif", server.ingested[0].Source)
	assert.Equal(t, "coverage.lcov", server.ingested[1].Source)
}

func TestRunServer_SendsToolFailures(t *testing.T) {
	failure := evidencedto.Evidence{
		Subtype: "tool_execution", Source: "bazel", CollectedAt: time.Now().UTC(),
		ToolExecution: &evidencedto.ToolExecution{Failures: []evidencedto.ToolFailure{{Tool: "bazel", Reason: "did not build"}}},
	}
	server := newRecordingServer()

	_, _, err := runServer(t, server, collectevidence.Result{Evidences: []evidencedto.Evidence{minimalEvidence(), failure}}, judgeworkspace.Options{})

	require.NoError(t, err)
	require.Len(t, server.ingested, 2)
	assert.Equal(t, "tool_execution", server.ingested[1].Subtype)
	assert.Equal(t, "did not build", server.ingested[1].ToolExecution.Failures[0].Reason)
}

func architectureEvidence(violations ...evidencedto.Violation) *evidencedto.Evidence {
	return &evidencedto.Evidence{
		Subtype:      "architecture",
		Source:       "archtest",
		CollectedAt:  time.Now().UTC(),
		Architecture: &evidencedto.Architecture{Violations: violations},
	}
}

func TestRunServer_SendsTheFullArchitectureEvidenceIncludingTheKnownViolations(t *testing.T) {
	known := evidencedto.Violation{Rule: "layer", SourcePkg: "api", TargetPkg: "domain", Message: "known"}
	fresh := evidencedto.Violation{Rule: "layer", SourcePkg: "ui", TargetPkg: "infra", Message: "new"}
	collected := collectevidence.Result{
		Evidences: []evidencedto.Evidence{minimalEvidence(), *architectureEvidence(known, fresh)},
	}
	server := newRecordingServer()

	_, _, err := runServer(t, server, collected, judgeworkspace.Options{})

	require.NoError(t, err)
	sent := server.architecture()
	require.Len(t, sent, 1)
	assert.Len(t, sent[0].Architecture.Violations, 2)
}

func TestRunServer_SendsArchitectureEvidenceWithoutViolationsWhenItWasEvaluatedAndFoundNone(t *testing.T) {
	collected := collectevidence.Result{Evidences: []evidencedto.Evidence{minimalEvidence(), *architectureEvidence()}}
	server := newRecordingServer()

	_, _, err := runServer(t, server, collected, judgeworkspace.Options{})

	require.NoError(t, err)
	sent := server.architecture()
	require.Len(t, sent, 1)
	assert.Empty(t, sent[0].Architecture.Violations)
}

func TestRunServer_SendsNoArchitectureEvidenceWhenArchitectureWasNotEvaluated(t *testing.T) {
	server := newRecordingServer()

	_, _, err := runServer(t, server, withMinimalEvidence(), judgeworkspace.Options{})

	require.NoError(t, err)
	assert.Empty(t, server.architecture())
}

func TestRunServer_ReportsWhatTheCollectorsCouldNotMeasure(t *testing.T) {
	tests := []struct {
		name      string
		collected collectevidence.Result
		want      sendtoserver.Report
	}{
		{name: "tests run and passed", collected: collectevidence.Result{Tests: collectevidence.TestsPassed}, want: sendtoserver.Report{Tests: "passed"}},
		{name: "tests failed so there is no coverage", collected: collectevidence.Result{Tests: collectevidence.TestsFailed, NoCoverageData: true, CoverageWarning: collectevidence.CoverageWarningTestsFailed}, want: sendtoserver.Report{Tests: "failed", CoverageGap: "tests_failed"}},
		{name: "tests incomplete", collected: collectevidence.Result{Tests: collectevidence.TestsIncomplete}, want: sendtoserver.Report{Tests: "incomplete"}},
		{name: "no tests were found", collected: collectevidence.Result{Tests: collectevidence.TestsNotRun, NoCoverageData: true, CoverageWarning: collectevidence.CoverageWarningNoTests}, want: sendtoserver.Report{Tests: "not_run", CoverageGap: "no_tests"}},
		{name: "no coverage data", collected: collectevidence.Result{Tests: collectevidence.TestsPassed, NoCoverageData: true}, want: sendtoserver.Report{Tests: "passed", CoverageGap: "no_data"}},
		{name: "new code could not be determined", collected: collectevidence.Result{Tests: collectevidence.TestsPassed, NewCodeUnmeasured: true}, want: sendtoserver.Report{Tests: "passed", NewCodeGap: true}},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			server := newRecordingServer()
			tcase.collected.Evidences = []evidencedto.Evidence{minimalEvidence()}

			_, _, err := runServer(t, server, tcase.collected, judgeworkspace.Options{})

			require.NoError(t, err)
			assert.Equal(t, []sendtoserver.Report{tcase.want}, server.reported)
		})
	}
}

func TestRunServer_TheServerLearnsWhenTheAnalysisStarted(t *testing.T) {
	server := newRecordingServer()

	_, _, err := runServer(t, server, withMinimalEvidence(), judgeworkspace.Options{})

	require.NoError(t, err)
	assert.Equal(t, []time.Time{analysisStart}, server.starts)
}

func TestRunServer_AnAbsoluteRunIsAFreshEvaluation(t *testing.T) {
	server := newRecordingServer()

	_, _, err := runServer(t, server, withMinimalEvidence(), judgeworkspace.Options{Absolute: true})

	require.NoError(t, err)
	assert.Equal(t, []bool{true}, server.opened)
}

func TestRunServer_ARegularRunIsNotAFreshEvaluation(t *testing.T) {
	server := newRecordingServer()

	_, _, err := runServer(t, server, withMinimalEvidence(), judgeworkspace.Options{})

	require.NoError(t, err)
	assert.Equal(t, []bool{false}, server.opened)
}

func TestRunServer_SendsTheGateOfTheConfigurationToAProjectWithout(t *testing.T) {
	server := newRecordingServer()
	gate := sendtoserver.Gate{Rules: []sendtoserver.GateRule{{Subtype: "secrets", Strategy: "zero_tolerance"}}}
	deps, projectRepo, _, _ := serverDeps(t, server)
	deps.Server = sendtoserver.NewHandler(&gateless{recordingServer: server}, noSources{})
	project := newTestProject(t, projectRepo)

	_, err := judgeworkspace.RunServer(context.Background(), deps, "/workspace", withMinimalEvidence(),
		localTenantID, project.ID().String(), "backend", "abc123", "main", time.Now(), withKey(judgeworkspace.Options{Gate: gate}))

	require.NoError(t, err)
	assert.Equal(t, []sendtoserver.Gate{gate}, server.adopted)
}

func TestRunProject_ALintAgainstAServerSavesNoBaselineToDiskSoItDoesNotSayItDid(t *testing.T) {
	server := newRecordingServer()
	deps, projectRepo, _, _ := serverDeps(t, server)
	project := newTestProject(t, projectRepo)

	result, err := judgeworkspace.RunProject(
		context.Background(), deps, "/workspace", withMinimalEvidence(),
		localTenantID, project.ID().String(), "backend", "abc123", "main",
		analysisStart, withKey(judgeworkspace.Options{Quick: true}),
	)

	require.NoError(t, err)
	assert.False(t, result.FirstRun, "the baseline of a run with a server is the server's: nothing is written on this disk")
}

type gateless struct{ *recordingServer }

func (g *gateless) FindProject(ctx context.Context, key string) (sendtoserver.ProjectInfo, error) {
	project, err := g.recordingServer.FindProject(ctx, key)
	project.HasGate = false
	return project, err
}

func TestRunServer_TheRulingOfTheServerSaysItFailedForWhatIsNewWhenItSaysSo(t *testing.T) {
	yes, no := true, false
	server := newRecordingServer()
	server.judgement = sendtoserver.Judgement{Verdict: sendtoserver.Verdict{Outcome: "fail", Rulings: []sendtoserver.Ruling{
		{Subtype: "code_quality", Passed: false, FailedForWhatIsNew: &no},
		{Subtype: "code_quality", Passed: false, FailedForWhatIsNew: &yes},
		{Subtype: "made_up", Passed: false, FailedForWhatIsNew: &yes},
	}}}

	result, _, err := runServer(t, server, withMinimalEvidence(), judgeworkspace.Options{})

	require.NoError(t, err)
	require.Len(t, result.Rulings, 3)
	assert.False(t, result.Rulings[0].FailedForWhatIsNew, "the server said it failed for what was already there")
	assert.True(t, result.Rulings[1].FailedForWhatIsNew)
	assert.True(t, result.Rulings[2].FailedForWhatIsNew, "what the server says is not worked out again")
}

func TestRunServer_TheRulingsOfAServerThatDoesNotSayItAreWorkedOutFromTheirSubtype(t *testing.T) {
	server := newRecordingServer()
	server.judgement = sendtoserver.Judgement{Verdict: sendtoserver.Verdict{Outcome: "fail", Rulings: []sendtoserver.Ruling{
		{Subtype: "license", Passed: false}, {Subtype: "code_quality", Passed: false}, {Subtype: "made_up", Passed: false},
	}}}

	result, _, err := runServer(t, server, withMinimalEvidence(), judgeworkspace.Options{})

	require.NoError(t, err)
	require.Len(t, result.Rulings, 3)
	assert.False(t, result.Rulings[0].FailedForWhatIsNew, "license")
	assert.True(t, result.Rulings[1].FailedForWhatIsNew, "code_quality")
	assert.False(t, result.Rulings[2].FailedForWhatIsNew, "a subtype that is not one the gate accepts counts nothing")
}

func TestRunServer_AsksTheServerForTheKeyOfTheProjectNotForItsName(t *testing.T) {
	server := newRecordingServer()
	deps, projectRepo, _, _ := serverDeps(t, server)
	project := newTestProject(t, projectRepo)

	_, err := judgeworkspace.RunServer(context.Background(), deps, "/workspace", withMinimalEvidence(),
		localTenantID, project.ID().String(), "My Service", "abc123", "main", time.Now(), judgeworkspace.Options{ProjectKey: "my-service"})

	require.NoError(t, err)
	assert.Equal(t, []string{"my-service"}, server.asked)
}

func TestRunServer_CreatesTheProjectWithItsKeyAndItsName(t *testing.T) {
	server := newRecordingServer()
	server.failAt["find"] = sendtoserver.ErrProjectNotFound
	deps, projectRepo, _, _ := serverDeps(t, server)
	project := newTestProject(t, projectRepo)

	_, err := judgeworkspace.RunServer(context.Background(), deps, "/workspace", withMinimalEvidence(),
		localTenantID, project.ID().String(), "My Service", "abc123", "main", time.Now(), judgeworkspace.Options{ProjectKey: "my-service"})

	require.NoError(t, err)
	assert.Equal(t, []string{"my-service|My Service"}, server.created)
}

func TestRunServer_NamesTheDefaultBranchHintAfterTheKey(t *testing.T) {
	server := newRecordingServer()
	server.defaultBranch = "master"
	deps, projectRepo, _, logs := serverDeps(t, server)
	project := newTestProject(t, projectRepo)

	_, err := judgeworkspace.RunServer(context.Background(), deps, "/workspace", withMinimalEvidence(),
		localTenantID, project.ID().String(), "My Service", "abc123", "main", time.Now(), judgeworkspace.Options{ProjectKey: "my-service", DefaultBranch: "main"})

	require.NoError(t, err)
	assert.Equal(t, []judgeworkspace.DefaultBranchDifference{{ProjectKey: "my-service", Server: "master", Declared: "main"}}, logs.differences)
}

func TestRunServer_WarnsOnceWhenTheDefaultBranchOfTheServerDiffers(t *testing.T) {
	server := newRecordingServer()
	server.defaultBranch = "master"

	_, logs, err := runServer(t, server, withMinimalEvidence(), judgeworkspace.Options{DefaultBranch: "main"})

	require.NoError(t, err)
	require.Len(t, logs.differences, 1)
	assert.Equal(t, "master", logs.differences[0].Server)
	assert.Equal(t, "main", logs.differences[0].Declared)
}

func TestRunServer_SaysNothingWhenTheDefaultBranchesAgree(t *testing.T) {
	server := newRecordingServer()

	_, logs, err := runServer(t, server, withMinimalEvidence(), judgeworkspace.Options{DefaultBranch: "main"})

	require.NoError(t, err)
	assert.Empty(t, logs.differences)
}

func runProjectWithServer(t *testing.T, opts judgeworkspace.Options) (judgeworkspace.ProjectResult, *recordingServer, error) {
	t.Helper()
	server := newRecordingServer()
	deps, projectRepo, _, _ := serverDeps(t, server)
	project := newTestProject(t, projectRepo)

	result, err := judgeworkspace.RunProject(
		context.Background(), deps, "/workspace", withMinimalEvidence(),
		localTenantID, project.ID().String(), "backend", "abc123", "main",
		time.Now(), withKey(opts),
	)
	if err != nil {
		return result, server, fmt.Errorf("run project: %w", err)
	}
	return result, server, nil
}

func TestRunProject_NoBaselineUpdateJudgesLocallyWithoutTheServer(t *testing.T) {
	result, server, err := runProjectWithServer(t, judgeworkspace.Options{NoBaselineUpdate: true})

	require.NoError(t, err)
	assert.Equal(t, "pass", result.Verdict)
	assert.Equal(t, judgeworkspace.JudgedByLocal, result.JudgedBy)
	assert.Empty(t, server.calls)
}

func TestRunProject_QuickRunJudgesLocallyWithoutTheServer(t *testing.T) {
	result, server, err := runProjectWithServer(t, judgeworkspace.Options{Quick: true})

	require.NoError(t, err)
	assert.Equal(t, judgeworkspace.JudgedByLocal, result.JudgedBy)
	assert.Empty(t, server.calls)
}

func TestRunProject_FullRunIsJudgedByTheServer(t *testing.T) {
	result, server, err := runProjectWithServer(t, judgeworkspace.Options{})

	require.NoError(t, err)
	assert.Equal(t, judgeworkspace.JudgedByServer, result.JudgedBy)
	assert.NotEmpty(t, server.calls)
}

func TestRunProject_WithoutServerRunsLocally(t *testing.T) {
	deps, projectRepo := newTestDeps(t)
	project := newTestProject(t, projectRepo)

	result, err := judgeworkspace.RunProject(
		context.Background(), deps, "/workspace", withMinimalEvidence(),
		localTenantID, project.ID().String(), "backend", "abc123", "main",
		time.Now(), judgeworkspace.Options{},
	)

	require.NoError(t, err)
	assert.Equal(t, "pass", result.Verdict)
	assert.Equal(t, judgeworkspace.JudgedByLocal, result.JudgedBy)
}

func failingGate(t *testing.T) gatepolicy.Policy {
	t.Helper()
	rule, err := gatepolicy.NewRule("code_quality", gatepolicy.StrategyZeroTolerance)
	require.NoError(t, err)
	gate, err := gatepolicy.NewPolicy([]gatepolicy.Rule{rule})
	require.NoError(t, err)
	return gate
}

func runServerOnBranch(t *testing.T, server *recordingServer, branch string, opts judgeworkspace.Options) (judgeworkspace.ProjectResult, *observed, error) {
	t.Helper()
	deps, projectRepo, _, logs := serverDeps(t, server)
	project := newTestProject(t, projectRepo)
	result, err := judgeworkspace.RunServer(
		context.Background(), deps, "/workspace", withMinimalEvidence(),
		localTenantID, project.ID().String(), "backend", "abc123", branch,
		analysisStart, withKey(opts),
	)
	if err != nil {
		return result, logs, fmt.Errorf("run server: %w", err)
	}
	return result, logs, nil
}

func TestRunServer_ACheckoutWithoutABranchFilesNothingAndSaysToPassPRBranch(t *testing.T) {
	server := newRecordingServer()

	result, logs, err := runServerOnBranch(t, server, "HEAD", judgeworkspace.Options{PRNumber: 42, PRTitle: "fix"})

	require.NoError(t, err)
	assert.Equal(t, "pass", result.Verdict)
	assert.Empty(t, server.filings, "a request that is known to fail is not sent")
	assert.Equal(t, "the checkout has no branch, so the source branch of the pull request is unknown: pass --pr-branch", result.PullRequestNotFiled)
	assert.Empty(t, logs.String())
}

func TestRunProject_AServerThatWasNotUsedForTheRunSaysThePullRequestWasNotFiledAndWhy(t *testing.T) {
	server := newRecordingServer()
	deps, projectRepo, _, _ := serverDeps(t, server)
	project := newTestProject(t, projectRepo)

	result, err := judgeworkspace.RunProject(
		context.Background(), deps, "/workspace", withMinimalEvidence(),
		localTenantID, project.ID().String(), "backend", "abc123", "feature",
		analysisStart, withKey(judgeworkspace.Options{NoBaselineUpdate: true, PRNumber: 42, PRTitle: "fix"}),
	)

	require.NoError(t, err)
	assert.Empty(t, server.filings)
	assert.Contains(t, result.PullRequestNotFiled, "the run was not sent to the server")
}

func TestRunServer_ACheckoutWithoutABranchFilesThePullRequestWhenTheSourceIsGiven(t *testing.T) {
	server := newRecordingServer()

	_, _, err := runServerOnBranch(t, server, "HEAD", judgeworkspace.Options{PRNumber: 42, PRBranch: "feat/fix"})

	require.NoError(t, err)
	require.Len(t, server.filings, 1)
	assert.Equal(t, "feat/fix", server.filings[0].SourceBranch)
	assert.Equal(t, "HEAD", server.filings[0].RunBranch)
}

type serverDownFromTheSecondProject struct {
	*recordingServer
	*scriptedServer
	found int
}

func (s *serverDownFromTheSecondProject) FindProject(ctx context.Context, key string) (sendtoserver.ProjectInfo, error) {
	s.found++
	if s.found > 1 {
		return sendtoserver.ProjectInfo{}, errServerDown
	}
	return s.recordingServer.FindProject(ctx, key)
}

func TestExecute_AServerThatFailsOnTheSecondProjectLeavesTheFirstJudgedAndNamesTheOtherNotJudged(t *testing.T) {
	setup := newFixture(t)
	setup.deps.Collect = collectevidence.NewHandler(failsForTarget{target: "//nowhere/...", err: errors.New("unused")}, nil, nil, parsefind.NewHandler(map[string]parsefind.Parser{"sarif": noFindings{}}), nil, nil)
	setup.declare(t, theProject("a"))
	second := theProject("b")
	second.ID = setup.registrar.view.Projects[0].ID
	setup.registrar.view.Projects = append(setup.registrar.view.Projects, second)
	setup.registrar.view.ServerURL = sendingServer
	remote := &serverDownFromTheSecondProject{recordingServer: newRecordingServer(), scriptedServer: &scriptedServer{}}
	setup.deps.Connector = func(string, string, string) (judgeworkspace.RemoteServer, error) { return remote, nil }

	result, err := setup.execute(t, t.TempDir())

	require.NoError(t, err)
	require.Len(t, result.Projects, 2)
	assert.Equal(t, "pass", result.Projects[0].Verdict)
	assert.Equal(t, judgeworkspace.JudgedByServer, result.Projects[0].JudgedBy)
	assert.Equal(t, "fail", result.Projects[1].Verdict)
	assert.Contains(t, result.Projects[1].NotJudged, sendingServer)
	assert.Contains(t, result.Projects[1].NotJudged, "server down")
	assert.True(t, result.Unapproved())
}

func TestRunServer_AnAbsoluteRunFailsForNothingThatIsNewWhateverTheServerSaysOrNot(t *testing.T) {
	yes := true
	server := newRecordingServer()
	server.judgement = sendtoserver.Judgement{Verdict: sendtoserver.Verdict{Outcome: "fail", Rulings: []sendtoserver.Ruling{
		{Subtype: "code_quality", Passed: false},
		{Subtype: "code_quality", Passed: false, FailedForWhatIsNew: &yes},
	}}}

	result, _, err := runServer(t, server, withMinimalEvidence(), judgeworkspace.Options{Absolute: true})

	require.NoError(t, err)
	require.Len(t, result.Rulings, 2)
	assert.False(t, result.Rulings[0].FailedForWhatIsNew)
	assert.False(t, result.Rulings[1].FailedForWhatIsNew)
}

const sendingServer = "https://gavel.example.com"
