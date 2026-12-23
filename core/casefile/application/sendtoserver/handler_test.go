package sendtoserver_test

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	parsecov "github.com/usegavel/gavel/core/casefile/application/parsecoverage"
	parsefind "github.com/usegavel/gavel/core/casefile/application/parsefindings"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
)

const emptySARIF = `{"$schema":"https://json.schemastore.org/sarif-2.1.0.json","version":"2.1.0","runs":[{"tool":{"driver":{"name":"gavel","informationUri":"https://gavel.dev","rules":[]}},"results":[]}]}`

var evaluatedAt = time.Date(2025, 6, 20, 10, 0, 0, 0, time.UTC)

type fixture struct {
	server   *fakeServer
	findings *recordingFindingsParser
	coverage *recordingCoverageParser
	logs     *bytes.Buffer
	handler  *sendtoserver.Handler
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	server := newFakeServer()
	findings := &recordingFindingsParser{}
	coverage := &recordingCoverageParser{}
	logs := &bytes.Buffer{}
	handler := sendtoserver.NewHandler(
		server,
		parsefind.NewHandler(map[string]parsefind.Parser{"sarif": findings}),
		parsecov.NewHandler(map[string]parsecov.Parser{"lcov": coverage}),
		directoryReader{},
		sendtoserver.WithLogger(slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))),
		sendtoserver.WithClock(func() time.Time { return evaluatedAt }),
	)
	return fixture{server: server, findings: findings, coverage: coverage, logs: logs, handler: handler}
}

func command(t *testing.T, evidence sendtoserver.Evidence, opts ...sendtoserver.CommandOption) sendtoserver.Command {
	t.Helper()
	cmd, err := sendtoserver.NewCommand("backend", "abc123", "main", evidence,
		sendtoserver.Verdict{Outcome: "pass"}, sendtoserver.Counters{}, opts...)
	require.NoError(t, err)
	return cmd
}

func sarifFile(source string) sendtoserver.RawEvidence {
	return sendtoserver.RawEvidence{Format: "sarif", Source: source, Data: []byte(`{}`)}
}

func TestExecute_SendsTheRunToTheServerInOrder(t *testing.T) {
	fx := newFixture(t)
	architecture := &evidencedto.Evidence{Subtype: "architecture", Source: "archtest", Architecture: &evidencedto.Architecture{}}
	cmd := command(t, sendtoserver.Evidence{
		SARIF:        []sendtoserver.RawEvidence{sarifFile("tool.sarif")},
		LCOV:         []byte("SF:a.go\nDA:1,1\nend_of_record\n"),
		Architecture: architecture,
	})

	_, err := fx.handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, []string{"find", "open", "ingest", "ingest", "ingest", "finalize"}, fx.server.calls)
	require.Len(t, fx.server.ingested, 3)
	assert.Equal(t, "tool.sarif", fx.server.ingested[0].Source)
	assert.Equal(t, "coverage.lcov", fx.server.ingested[1].Source)
	assert.Equal(t, "architecture", fx.server.ingested[2].Subtype)
	assert.Equal(t, []string{projectID + "|abc123|main"}, fx.server.opened)
}

func TestExecute_SendsAnEmptyReportWhenNothingWasCollected(t *testing.T) {
	fx := newFixture(t)

	_, err := fx.handler.Execute(context.Background(), command(t, sendtoserver.Evidence{}))

	require.NoError(t, err)
	require.Len(t, fx.server.ingested, 1)
	assert.Equal(t, "backend.empty.sarif", fx.server.ingested[0].Source)
	assert.Equal(t, "code_quality", fx.server.ingested[0].Subtype)
	require.Len(t, fx.findings.data, 1)
	assert.JSONEq(t, emptySARIF, string(fx.findings.data[0]))
}

func TestExecute_SendsTheCoverageAloneWithoutTheEmptyReport(t *testing.T) {
	fx := newFixture(t)

	_, err := fx.handler.Execute(context.Background(), command(t, sendtoserver.Evidence{LCOV: []byte("SF:a.go\nDA:1,1\nend_of_record\n")}))

	require.NoError(t, err)
	require.Len(t, fx.server.ingested, 1)
	assert.Equal(t, "coverage.lcov", fx.server.ingested[0].Source)
	assert.Equal(t, "coverage", fx.server.ingested[0].Subtype)
	assert.Empty(t, fx.findings.data)
}

func TestExecute_SkipsEvidenceFilesOfFormatSource(t *testing.T) {
	fx := newFixture(t)
	evidence := sendtoserver.Evidence{SARIF: []sendtoserver.RawEvidence{{Format: "source", Source: "x", Data: []byte("x")}, sarifFile("tool.sarif")}}

	_, err := fx.handler.Execute(context.Background(), command(t, evidence))

	require.NoError(t, err)
	require.Len(t, fx.server.ingested, 1)
	assert.Equal(t, "tool.sarif", fx.server.ingested[0].Source)
}

func TestExecute_KeepsTheBridgeProvenanceOfRawFiles(t *testing.T) {
	fx := newFixture(t)
	fingerprint, err := finding.NewFingerprintID("fp")
	require.NoError(t, err)
	fx.findings.results = []parsefind.Parsed{{RuleID: "r", Severity: finding.SeverityWarning, FilePath: "a.sh", Line: 1, FingerprintID: fingerprint}}
	file := sarifFile("shellcheck")
	file.Provenance = "bridge"

	_, err = fx.handler.Execute(context.Background(), command(t, sendtoserver.Evidence{SARIF: []sendtoserver.RawEvidence{file}}))

	require.NoError(t, err)
	require.Len(t, fx.server.ingested, 1)
	require.Len(t, fx.server.ingested[0].Findings, 1)
	assert.Equal(t, "bridge", fx.server.ingested[0].Findings[0].Provenance)
	assert.Equal(t, "shellcheck", fx.server.ingested[0].Findings[0].Tool)
}

func TestExecute_RejectsAnUnknownEvidenceFormat(t *testing.T) {
	fx := newFixture(t)
	evidence := sendtoserver.Evidence{SARIF: []sendtoserver.RawEvidence{{Format: "xml", Source: "a.xml", Data: []byte("<a/>")}}}

	_, err := fx.handler.Execute(context.Background(), command(t, evidence))

	require.Error(t, err)
	assert.Contains(t, err.Error(), `parse xml evidence "a.xml"`)
	assert.Contains(t, err.Error(), `unknown evidence format "xml"`)
}

func TestExecute_CreatesTheProjectWhenTheServerDoesNotKnowIt(t *testing.T) {
	fx := newFixture(t)
	fx.server.found = false

	_, err := fx.handler.Execute(context.Background(), command(t, sendtoserver.Evidence{}, sendtoserver.WithTargetPattern("//backend/...")))

	require.NoError(t, err)
	assert.Equal(t, []string{"find", "create", "open", "ingest", "finalize"}, fx.server.calls)
	assert.Equal(t, []string{"backend|backend|//backend/..."}, fx.server.created)
}

func TestExecute_CreatesTheProjectWithTheWholeWorkspaceWhenNoPatternIsGiven(t *testing.T) {
	fx := newFixture(t)
	fx.server.found = false

	_, err := fx.handler.Execute(context.Background(), command(t, sendtoserver.Evidence{}))

	require.NoError(t, err)
	assert.Equal(t, []string{"backend|backend|//..."}, fx.server.created)
}

func TestExecute_ReportsTheCreationFailureWhenTheProjectCannotBeFetchedNorCreated(t *testing.T) {
	fx := newFixture(t)
	fx.server.found = false
	fx.server.failAt["create"] = errServer

	_, err := fx.handler.Execute(context.Background(), command(t, sendtoserver.Evidence{}))

	require.ErrorIs(t, err, errServer)
	assert.Contains(t, err.Error(), "fetch project")
	assert.Equal(t, []string{"find", "create"}, fx.server.calls)
}

func TestExecute_StopsWhenTheCaseFileCannotBeOpened(t *testing.T) {
	fx := newFixture(t)
	fx.server.failAt["open"] = errServer

	_, err := fx.handler.Execute(context.Background(), command(t, sendtoserver.Evidence{}))

	require.ErrorIs(t, err, errServer)
	assert.Contains(t, err.Error(), "open case file")
	assert.Equal(t, []string{"find", "open"}, fx.server.calls)
}

func TestExecute_StopsWhenEvidenceCannotBeIngested(t *testing.T) {
	fx := newFixture(t)
	fx.server.failAt["ingest"] = errServer

	_, err := fx.handler.Execute(context.Background(), command(t, sendtoserver.Evidence{SARIF: []sendtoserver.RawEvidence{sarifFile("a.sarif"), sarifFile("b.sarif")}}))

	require.ErrorIs(t, err, errServer)
	assert.Contains(t, err.Error(), "ingest sarif evidence")
	assert.Equal(t, []string{"find", "open", "ingest"}, fx.server.calls)
}

func TestExecute_StopsWhenArchitectureEvidenceCannotBeIngested(t *testing.T) {
	fx := newFixture(t)
	fx.server.failSubtype["architecture"] = errServer
	architecture := &evidencedto.Evidence{Subtype: "architecture", Source: "archtest", Architecture: &evidencedto.Architecture{}}

	_, err := fx.handler.Execute(context.Background(), command(t, sendtoserver.Evidence{SARIF: []sendtoserver.RawEvidence{sarifFile("a.sarif")}, Architecture: architecture}))

	require.ErrorIs(t, err, errServer)
	assert.Contains(t, err.Error(), "ingest architecture evidence")
	assert.Equal(t, []string{"find", "open", "ingest", "ingest"}, fx.server.calls)
}

func TestExecute_StopsWhenEvidenceCannotBeParsed(t *testing.T) {
	fx := newFixture(t)
	fx.findings.err = errServer

	_, err := fx.handler.Execute(context.Background(), command(t, sendtoserver.Evidence{SARIF: []sendtoserver.RawEvidence{sarifFile("tool.sarif")}}))

	require.ErrorIs(t, err, errServer)
	assert.Contains(t, err.Error(), `parse sarif evidence "tool.sarif"`)
	assert.Equal(t, []string{"find", "open"}, fx.server.calls)
}

func TestExecute_StopsWhenCoverageCannotBeParsed(t *testing.T) {
	fx := newFixture(t)
	fx.coverage.err = errServer

	_, err := fx.handler.Execute(context.Background(), command(t, sendtoserver.Evidence{LCOV: []byte("SF:a.go\n")}))

	require.ErrorIs(t, err, errServer)
	assert.Contains(t, err.Error(), `parse lcov evidence "coverage.lcov"`)
}

func TestExecute_StopsWhenTheSarifIsEmptyOfBytes(t *testing.T) {
	fx := newFixture(t)
	file := sendtoserver.RawEvidence{Format: "sarif", Source: "tool.sarif"}

	_, err := fx.handler.Execute(context.Background(), command(t, sendtoserver.Evidence{SARIF: []sendtoserver.RawEvidence{file}}))

	require.Error(t, err)
	assert.Contains(t, err.Error(), `parse sarif evidence "tool.sarif"`)
}

func TestExecute_FinalizesWithTheVerdictAndTheCounters(t *testing.T) {
	fx := newFixture(t)
	verdict := sendtoserver.Verdict{Outcome: "fail", Rulings: []sendtoserver.Ruling{{Subtype: "coverage", Passed: false, Detail: "60%"}}}
	counters := sendtoserver.Counters{FindingsCount: 7, CoveragePercent: 60.5, HasTracking: true, NewCount: 2, ExistingCount: 4, ResolvedCount: 1}
	cmd, err := sendtoserver.NewCommand("backend", "abc123", "main", sendtoserver.Evidence{}, verdict, counters)
	require.NoError(t, err)

	_, err = fx.handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	require.Len(t, fx.server.finalized, 1)
	assert.Equal(t, "fail", fx.server.finalized[0].Outcome)
	assert.Equal(t, verdict.Rulings, fx.server.finalized[0].Rulings)
	assert.Equal(t, evaluatedAt, fx.server.finalized[0].EvaluatedAt)
	assert.Equal(t, counters, fx.server.counters[0])
}

func TestExecute_ReportsAFinalizeFailureWithoutUploadingSources(t *testing.T) {
	fx := newFixture(t)
	fx.server.failAt["finalize"] = errServer
	workspace := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(workspace, "a.go"), []byte("package a"), 0o600))
	cmd := command(t, sendtoserver.Evidence{}, sendtoserver.WithSourceFiles(workspace, []evidencedto.Finding{{FilePath: "a.go"}}))

	_, err := fx.handler.Execute(context.Background(), cmd)

	require.ErrorIs(t, err, errServer)
	assert.NotContains(t, fx.server.calls, "upload")
}

func TestExecute_UploadsTheFilesOfTheFindingsOnce(t *testing.T) {
	fx := newFixture(t)
	workspace := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(workspace, "a.go"), []byte("package a"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(workspace, "b.go"), []byte("package b"), 0o600))
	findings := []evidencedto.Finding{{FilePath: "a.go"}, {FilePath: ""}, {FilePath: "a.go"}, {FilePath: "missing.go"}, {FilePath: "b.go"}}

	_, err := fx.handler.Execute(context.Background(), command(t, sendtoserver.Evidence{}, sendtoserver.WithSourceFiles(workspace, findings)))

	require.NoError(t, err)
	require.Len(t, fx.server.uploaded, 1)
	assert.Equal(t, []sendtoserver.SourceFile{{Path: "a.go", Content: "package a"}, {Path: "b.go", Content: "package b"}}, fx.server.uploaded[0])
	assert.Contains(t, fx.logs.String(), "skip source upload")
}

func TestExecute_UploadsNothingWithoutWorkspaceOrFindings(t *testing.T) {
	fx := newFixture(t)
	findings := []evidencedto.Finding{{FilePath: "a.go"}}

	_, err := fx.handler.Execute(context.Background(), command(t, sendtoserver.Evidence{}, sendtoserver.WithSourceFiles("", findings)))
	require.NoError(t, err)
	_, err = fx.handler.Execute(context.Background(), command(t, sendtoserver.Evidence{}, sendtoserver.WithSourceFiles(t.TempDir(), nil)))
	require.NoError(t, err)

	assert.Empty(t, fx.server.uploaded)
	assert.NotContains(t, fx.server.calls, "upload")
}

func TestExecute_UploadsNothingWhenNoFindingFileCanBeRead(t *testing.T) {
	fx := newFixture(t)

	_, err := fx.handler.Execute(context.Background(), command(t, sendtoserver.Evidence{}, sendtoserver.WithSourceFiles(t.TempDir(), []evidencedto.Finding{{FilePath: "gone.go"}})))

	require.NoError(t, err)
	assert.NotContains(t, fx.server.calls, "upload")
}

func TestExecute_OnlyWarnsWhenTheSourceUploadFails(t *testing.T) {
	fx := newFixture(t)
	fx.server.failAt["upload"] = errServer
	workspace := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(workspace, "a.go"), []byte("package a"), 0o600))

	_, err := fx.handler.Execute(context.Background(), command(t, sendtoserver.Evidence{}, sendtoserver.WithSourceFiles(workspace, []evidencedto.Finding{{FilePath: "a.go"}})))

	require.NoError(t, err)
	assert.Contains(t, fx.logs.String(), "level=WARN msg=\"source upload failed\"")
}

func TestExecute_FilesThePleadingAfterTheSubmission(t *testing.T) {
	fx := newFixture(t)
	pleading := sendtoserver.Pleading{Number: 7, Title: "t", Petitioner: "a", SourceBranch: "b"}

	result, err := fx.handler.Execute(context.Background(), command(t, sendtoserver.Evidence{}, sendtoserver.WithPleading(pleading)))

	require.NoError(t, err)
	require.NoError(t, result.PleadingFailure)
	assert.Equal(t, []sendtoserver.PleadingFiling{{Project: "backend", Number: 7, Title: "t", Petitioner: "a", SourceBranch: "b", TargetBranch: "main", CommitSHA: "abc123"}}, fx.server.filings)
	assert.Equal(t, "pleading", fx.server.calls[len(fx.server.calls)-1])
}

func TestExecute_DoesNotFileAPleadingWithoutOne(t *testing.T) {
	fx := newFixture(t)

	_, err := fx.handler.Execute(context.Background(), command(t, sendtoserver.Evidence{}))

	require.NoError(t, err)
	assert.NotContains(t, fx.server.calls, "pleading")
}

func TestExecute_ReturnsAPleadingFailureWithoutFailing(t *testing.T) {
	fx := newFixture(t)
	fx.server.failAt["pleading"] = errServer

	result, err := fx.handler.Execute(context.Background(), command(t, sendtoserver.Evidence{}, sendtoserver.WithPleading(sendtoserver.Pleading{Number: 7})))

	require.NoError(t, err)
	require.ErrorIs(t, result.PleadingFailure, errServer)
}

func TestExecute_FilesThePleadingEvenWhenTheSubmissionFailsIfAskedTo(t *testing.T) {
	fx := newFixture(t)
	fx.server.failAt["open"] = errServer
	cmd := command(t, sendtoserver.Evidence{}, sendtoserver.WithPleading(sendtoserver.Pleading{Number: 7}), sendtoserver.WithPleadingAfterFailure())

	result, err := fx.handler.Execute(context.Background(), cmd)

	require.ErrorIs(t, err, errServer)
	require.NoError(t, result.PleadingFailure)
	assert.Len(t, fx.server.filings, 1)
}

func TestExecute_DoesNotFileThePleadingWhenTheSubmissionFailsByDefault(t *testing.T) {
	fx := newFixture(t)
	fx.server.failAt["open"] = errServer

	_, err := fx.handler.Execute(context.Background(), command(t, sendtoserver.Evidence{}, sendtoserver.WithPleading(sendtoserver.Pleading{Number: 7})))

	require.ErrorIs(t, err, errServer)
	assert.Empty(t, fx.server.filings)
}

func TestNewHandler_RejectsMissingCollaborators(t *testing.T) {
	findings := parsefind.NewHandler(map[string]parsefind.Parser{"sarif": &recordingFindingsParser{}})
	coverage := parsecov.NewHandler(map[string]parsecov.Parser{"lcov": &recordingCoverageParser{}})

	assert.Panics(t, func() { sendtoserver.NewHandler(nil, findings, coverage, directoryReader{}) })
	assert.Panics(t, func() { sendtoserver.NewHandler(newFakeServer(), nil, coverage, directoryReader{}) })
	assert.Panics(t, func() { sendtoserver.NewHandler(newFakeServer(), findings, nil, directoryReader{}) })
	assert.Panics(t, func() { sendtoserver.NewHandler(newFakeServer(), findings, coverage, nil) })
}
