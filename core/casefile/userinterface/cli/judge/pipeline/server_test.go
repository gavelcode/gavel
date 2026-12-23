package pipeline

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	parsecov "github.com/usegavel/gavel/core/casefile/application/parsecoverage"
	parsefind "github.com/usegavel/gavel/core/casefile/application/parsefindings"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/domain/aggregates"
	projectmemory "github.com/usegavel/gavel/core/project/infrastructure/memory"
	"github.com/usegavel/gavel/core/project/projecttest"
)

const (
	testProjectID  = "550e8400-e29b-41d4-a716-446655440000"
	testCaseFileID = "660e8400-e29b-41d4-a716-446655440000"
)

var errServerDown = errors.New("server down")

type recordingServer struct {
	mu       sync.Mutex
	calls    []string
	failAt   map[string]error
	ingested []evidencedto.Evidence
	verdicts []sendtoserver.Verdict
	counters []sendtoserver.Counters
	filings  []sendtoserver.PleadingFiling
}

func newRecordingServer() *recordingServer {
	return &recordingServer{failAt: map[string]error{}}
}

func (s *recordingServer) record(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, name)
	return s.failAt[name]
}

func (s *recordingServer) FindProject(_ context.Context, _ string) (string, error) {
	return testProjectID, s.record("find")
}

func (s *recordingServer) CreateProject(_ context.Context, _, _, _ string) (string, error) {
	return testProjectID, s.record("create")
}

func (s *recordingServer) OpenCaseFile(_ context.Context, _, _, _ string) (string, error) {
	return testCaseFileID, s.record("open")
}

func (s *recordingServer) IngestEvidence(_ context.Context, _ string, evidence evidencedto.Evidence) error {
	s.mu.Lock()
	s.ingested = append(s.ingested, evidence)
	s.mu.Unlock()
	return s.record("ingest")
}

func (s *recordingServer) Finalize(_ context.Context, _ string, verdict sendtoserver.Verdict, counters sendtoserver.Counters) error {
	s.mu.Lock()
	s.verdicts = append(s.verdicts, verdict)
	s.counters = append(s.counters, counters)
	s.mu.Unlock()
	return s.record("finalize")
}

func (s *recordingServer) UploadSource(_ context.Context, _, _ string, _ []sendtoserver.SourceFile) error {
	return s.record("upload")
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

type noSources struct{}

func (noSources) ReadSource(_, _ string) ([]byte, error) {
	return nil, errors.New("no sources")
}

func serverDeps(t *testing.T, server *recordingServer) (Deps, *projectmemory.ProjectRepository, *bytes.Buffer) {
	t.Helper()
	deps, projectRepo := newTestDeps(t)
	logs := &bytes.Buffer{}
	deps.Log = slog.New(slog.NewTextHandler(logs, nil))
	deps.Server = sendtoserver.NewHandler(
		server,
		parsefind.NewHandler(map[string]parsefind.Parser{"sarif": stubFindingsParser{}}),
		parsecov.NewHandler(map[string]parsecov.Parser{"lcov": stubCoverageParser{}}),
		noSources{},
	)
	return deps, projectRepo, logs
}

func newTestProject(t *testing.T, repo *projectmemory.ProjectRepository) aggregates.Project {
	t.Helper()
	project, err := aggregates.NewProject(tenant.LocalTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//backend/..."))
	require.NoError(t, err)
	require.NoError(t, repo.Save(context.Background(), project))
	return project
}

func runServer(t *testing.T, server *recordingServer, collected collectevidence.Result, opts Options) (Result, *bytes.Buffer, error) {
	t.Helper()
	deps, projectRepo, logs := serverDeps(t, server)
	project := newTestProject(t, projectRepo)
	result, err := RunServer(
		context.Background(), deps, "/workspace", collected,
		localTenantID, project.ID().String(), "backend", "abc123", "main",
		time.Now(), opts,
	)
	return result, logs, err
}

func withMinimalEvidence() collectevidence.Result {
	return collectevidence.Result{Evidences: []evidencedto.Evidence{minimalEvidence()}}
}

func TestRunServer_SubmitsToServer(t *testing.T) {
	server := newRecordingServer()

	result, _, err := runServer(t, server, withMinimalEvidence(), Options{Quick: true})

	require.NoError(t, err)
	assert.Equal(t, "pass", result.Verdict)
	assert.False(t, result.ServerFailed)
	assert.Equal(t, []string{"find", "open", "ingest", "finalize"}, server.calls)
}

func TestRunServer_SendsTheLocalVerdictRulingsAndCounters(t *testing.T) {
	server := newRecordingServer()
	deps, projectRepo, _ := serverDeps(t, server)
	project := newTestProject(t, projectRepo)

	result, err := RunServer(
		context.Background(), deps, "/workspace", withMinimalEvidence(),
		localTenantID, project.ID().String(), "backend", "abc123", "main",
		time.Now(), Options{Quick: true},
	)

	require.NoError(t, err)
	require.Len(t, server.verdicts, 1)
	assert.Equal(t, result.Verdict, server.verdicts[0].Outcome)
	require.Len(t, server.verdicts[0].Rulings, len(result.Rulings))
	for index, ruling := range result.Rulings {
		assert.Equal(t, finalizeRuling(ruling), server.verdicts[0].Rulings[index])
	}
	assert.Equal(t, sendtoserver.Counters{
		FindingsCount:   result.FindingsCount,
		CoveragePercent: result.CoveragePercent,
		HasTracking:     result.Delta.HasPrevious,
		NewCount:        result.Delta.NewCount,
		ExistingCount:   result.Delta.ExistingCount,
		ResolvedCount:   result.Delta.FixedCount,
	}, server.counters[0])
}

func finalizeRuling(ruling finalize.RulingView) sendtoserver.Ruling {
	return sendtoserver.Ruling{Subtype: ruling.Subtype, Passed: ruling.Passed, Detail: ruling.Detail}
}

func TestRunServer_ServerFailureNonRequired(t *testing.T) {
	server := newRecordingServer()
	server.failAt["open"] = errServerDown

	result, logs, err := runServer(t, server, withMinimalEvidence(), Options{Quick: true})

	require.NoError(t, err)
	assert.True(t, result.ServerFailed)
	assert.Contains(t, logs.String(), `level=WARN msg="server submission failed" project=backend error="open case file: server down"`)
}

func TestRunServer_ServerFailureRequired(t *testing.T) {
	server := newRecordingServer()
	server.failAt["open"] = errServerDown

	_, _, err := runServer(t, server, withMinimalEvidence(), Options{Quick: true, RequireSubmit: true})

	require.ErrorIs(t, err, errServerDown)
	assert.Contains(t, err.Error(), "submit to server")
}

func TestRunServer_FilesPleading(t *testing.T) {
	server := newRecordingServer()

	_, _, err := runServer(t, server, withMinimalEvidence(),
		Options{Quick: true, PRNumber: 42, PRTitle: "fix", PRAuthor: "user", PRBranch: "feat/fix"})

	require.NoError(t, err)
	assert.Equal(t, []sendtoserver.PleadingFiling{{
		Project: "backend", Number: 42, Title: "fix", Petitioner: "user",
		SourceBranch: "feat/fix", TargetBranch: "main", CommitSHA: "abc123",
	}}, server.filings)
}

func TestRunServer_DoesNotFileAPleadingWithoutAPullRequest(t *testing.T) {
	server := newRecordingServer()

	_, _, err := runServer(t, server, withMinimalEvidence(), Options{Quick: true})

	require.NoError(t, err)
	assert.Empty(t, server.filings)
}

func TestRunServer_FilePleadingWarning(t *testing.T) {
	server := newRecordingServer()
	server.failAt["pleading"] = errServerDown

	result, logs, err := runServer(t, server, withMinimalEvidence(), Options{Quick: true, PRNumber: 42})

	require.NoError(t, err)
	assert.Equal(t, "pass", result.Verdict)
	assert.False(t, result.ServerFailed)
	assert.Contains(t, logs.String(), `level=WARN msg="failed to file pleading" project=backend error="server down"`)
}

func TestRunServer_FilesThePleadingEvenWhenTheSubmissionFailsUnlessItIsRequired(t *testing.T) {
	tolerant := newRecordingServer()
	tolerant.failAt["open"] = errServerDown
	required := newRecordingServer()
	required.failAt["open"] = errServerDown

	_, _, tolerantErr := runServer(t, tolerant, withMinimalEvidence(), Options{Quick: true, PRNumber: 42})
	_, _, requiredErr := runServer(t, required, withMinimalEvidence(), Options{Quick: true, PRNumber: 42, RequireSubmit: true})

	require.NoError(t, tolerantErr)
	assert.Len(t, tolerant.filings, 1)
	require.Error(t, requiredErr)
	assert.Empty(t, required.filings)
}

func TestRunServer_RunLocalError(t *testing.T) {
	server := newRecordingServer()
	deps, _, _ := serverDeps(t, server)

	_, err := RunServer(
		context.Background(), deps, "/workspace", withMinimalEvidence(),
		localTenantID, "not-a-uuid", "backend", "abc123", "main",
		time.Now(), Options{Quick: true},
	)

	require.Error(t, err)
	assert.Empty(t, server.calls)
}

func runProjectWithServer(t *testing.T, opts Options) (Result, *recordingServer, error) {
	t.Helper()
	server := newRecordingServer()
	deps, projectRepo, _ := serverDeps(t, server)
	project := newTestProject(t, projectRepo)

	result, err := RunProject(
		context.Background(), deps, "/workspace", withMinimalEvidence(),
		localTenantID, project.ID().String(), "backend", "abc123", "main",
		time.Now(), opts,
	)
	return result, server, err
}

func TestRunProject_NoBaselineUpdateDoesNotSubmit(t *testing.T) {
	result, server, err := runProjectWithServer(t, Options{NoBaselineUpdate: true})

	require.NoError(t, err)
	assert.Equal(t, "pass", result.Verdict)
	assert.Empty(t, server.calls)
}

func TestRunProject_QuickRunDoesNotSubmit(t *testing.T) {
	result, server, err := runProjectWithServer(t, Options{Quick: true})

	require.NoError(t, err)
	assert.Equal(t, "pass", result.Verdict)
	assert.Empty(t, server.calls)
}

func TestRunProject_FullRunSubmits(t *testing.T) {
	_, server, err := runProjectWithServer(t, Options{})

	require.NoError(t, err)
	assert.NotEmpty(t, server.calls)
}

func TestRunProject_WithoutServerRunsLocally(t *testing.T) {
	deps, projectRepo := newTestDeps(t)
	project := newTestProject(t, projectRepo)

	result, err := RunProject(
		context.Background(), deps, "/workspace", withMinimalEvidence(),
		localTenantID, project.ID().String(), "backend", "abc123", "main",
		time.Now(), Options{},
	)

	require.NoError(t, err)
	assert.Equal(t, "pass", result.Verdict)
	assert.False(t, result.ServerFailed)
}

func TestRunProject_RequireSubmitWithNoBaselineUpdateFails(t *testing.T) {
	_, server, err := runProjectWithServer(t, Options{NoBaselineUpdate: true, RequireSubmit: true})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "--require-submit")
	assert.Empty(t, server.calls)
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
		Evidences:    []evidencedto.Evidence{minimalEvidence(), *architectureEvidence(fresh)},
		ArchEvidence: architectureEvidence(known, fresh),
		ArchIDs:      []string{"layer:api:domain", "layer:ui:infra"},
	}
	server := newRecordingServer()

	_, _, err := runServer(t, server, collected, Options{Quick: true, RequireSubmit: true})

	require.NoError(t, err)
	sent := server.architecture()
	require.Len(t, sent, 1)
	assert.Len(t, sent[0].Architecture.Violations, 2)
}

func TestRunServer_SendsArchitectureEvidenceWithoutViolationsWhenItWasEvaluatedAndFoundNone(t *testing.T) {
	collected := collectevidence.Result{Evidences: []evidencedto.Evidence{minimalEvidence()}, ArchEvidence: architectureEvidence(), ArchIDs: []string{}}
	server := newRecordingServer()

	_, _, err := runServer(t, server, collected, Options{Quick: true, RequireSubmit: true})

	require.NoError(t, err)
	sent := server.architecture()
	require.Len(t, sent, 1)
	assert.Empty(t, sent[0].Architecture.Violations)
}

func TestRunServer_SendsNoArchitectureEvidenceWhenArchitectureWasNotEvaluated(t *testing.T) {
	server := newRecordingServer()

	_, _, err := runServer(t, server, withMinimalEvidence(), Options{Quick: true, RequireSubmit: true})

	require.NoError(t, err)
	assert.Empty(t, server.architecture())
}

func TestRunServer_SendsTheRawFilesTheCollectorsProduced(t *testing.T) {
	collected := collectevidence.Result{
		Evidences: []evidencedto.Evidence{minimalEvidence()},
		RawSARIF:  []collectevidence.RawFile{{Format: "sarif", Source: "tool.sarif", Data: []byte(`{}`)}},
		RawLCOV:   []byte("SF:a.go\nDA:1,1\nend_of_record\n"),
	}
	server := newRecordingServer()

	_, _, err := runServer(t, server, collected, Options{Quick: true})

	require.NoError(t, err)
	require.Len(t, server.ingested, 2)
	assert.Equal(t, "tool.sarif", server.ingested[0].Source)
	assert.Equal(t, "coverage.lcov", server.ingested[1].Source)
}
