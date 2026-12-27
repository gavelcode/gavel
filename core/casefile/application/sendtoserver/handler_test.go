package sendtoserver_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
)

type fixture struct {
	server  *fakeServer
	logs    *bytes.Buffer
	handler *sendtoserver.Handler
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	server := newFakeServer()
	logs := &bytes.Buffer{}
	handler := sendtoserver.NewHandler(server, directoryReader{},
		sendtoserver.WithLogger(slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))))
	return fixture{server: server, logs: logs, handler: handler}
}

func command(t *testing.T, evidences []evidencedto.Evidence, opts ...sendtoserver.CommandOption) sendtoserver.Command {
	t.Helper()
	cmd, err := sendtoserver.NewCommand("backend", "abc123", "main", startedAt, evidences, sendtoserver.Report{Tests: "passed"}, opts...)
	require.NoError(t, err)
	return cmd
}

func evidenceOf(subtype, source string) evidencedto.Evidence {
	return evidencedto.Evidence{Subtype: subtype, Source: source}
}

func TestExecute_OpensTheCaseFileWithTheStartOfTheAnalysis(t *testing.T) {
	setup := newFixture(t)

	_, err := setup.handler.Execute(context.Background(), command(t, nil))

	require.NoError(t, err)
	require.Len(t, setup.server.opened, 1)
	assert.Contains(t, setup.server.opened[0], "|2026-06-01T10:30:00Z|")
}

func TestExecute_SendsTheScopeTheRunLookedAt(t *testing.T) {
	setup := newFixture(t)

	_, err := setup.handler.Execute(context.Background(), command(t, nil, sendtoserver.WithScope("//backend/...", []string{"//backend/legacy/..."})))

	require.NoError(t, err)
	assert.Equal(t, []*sendtoserver.RunScope{{Pattern: "//backend/...", Excludes: []string{"//backend/legacy/..."}}}, setup.server.scopes)
}

func TestExecute_WithoutAScopeSendsNone(t *testing.T) {
	setup := newFixture(t)

	_, err := setup.handler.Execute(context.Background(), command(t, nil))

	require.NoError(t, err)
	assert.Equal(t, []*sendtoserver.RunScope{nil}, setup.server.scopes)
}

func TestExecute_SendsTheRunToTheServerInOrderAndReturnsItsJudgement(t *testing.T) {
	setup := newFixture(t)
	setup.server.judgement = sendtoserver.Judgement{
		Verdict:  sendtoserver.Verdict{Outcome: "fail", Rulings: []sendtoserver.Ruling{{Subtype: "coverage", Detail: "70% (min 80%)"}}},
		Counters: sendtoserver.Counters{FindingsCount: 3, NewCount: 1, HasTracking: true},
	}
	evidences := []evidencedto.Evidence{evidenceOf("code_quality", "tool.sarif"), evidenceOf("coverage", "coverage.lcov"), evidenceOf("architecture", "archtest")}

	result, err := setup.handler.Execute(context.Background(), command(t, evidences))

	require.NoError(t, err)
	assert.Equal(t, []string{"find", "open", "ingest", "ingest", "ingest", "finalize"}, setup.server.calls)
	assert.Equal(t, []string{projectID + "|abc123|main|2026-06-01T10:30:00Z|false"}, setup.server.opened)
	assert.Equal(t, setup.server.judgement, result.Judgement)
	assert.Equal(t, []sendtoserver.Report{{Tests: "passed"}}, setup.server.reported)
}

func TestExecute_SendsNoEvidenceWhenNothingWasCollected(t *testing.T) {
	setup := newFixture(t)

	_, err := setup.handler.Execute(context.Background(), command(t, nil))

	require.NoError(t, err)
	assert.Empty(t, setup.server.ingested)
}

func TestExecute_OpensAFreshEvaluationWhenAbsolute(t *testing.T) {
	setup := newFixture(t)

	_, err := setup.handler.Execute(context.Background(), command(t, nil, sendtoserver.WithAbsolute()))

	require.NoError(t, err)
	assert.Equal(t, []string{projectID + "|abc123|main|2026-06-01T10:30:00Z|true"}, setup.server.opened)
}

func TestExecute_ReportsWhatTheClientCouldNotMeasure(t *testing.T) {
	setup := newFixture(t)
	report := sendtoserver.Report{Tests: "failed", CoverageGap: "tests_failed", NewCodeGap: true}
	cmd, err := sendtoserver.NewCommand("backend", "abc123", "main", startedAt, nil, report)
	require.NoError(t, err)

	_, err = setup.handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, []sendtoserver.Report{report}, setup.server.reported)
}

func TestExecute_CreatesTheProjectWithItsDefaultBranchWhenTheServerDoesNotKnowIt(t *testing.T) {
	setup := newFixture(t)
	setup.server.found = false

	_, err := setup.handler.Execute(context.Background(), command(t, nil, sendtoserver.WithTargetPattern("//backend/..."), sendtoserver.WithDefaultBranch("master")))

	require.NoError(t, err)
	assert.Equal(t, []string{"backend|backend|//backend/...|master"}, setup.server.created)
	assert.Equal(t, []string{"find", "create", "open", "finalize"}, setup.server.calls)
}

func TestExecute_CreatesTheProjectWithTheKeyAndTheNameItWasGiven(t *testing.T) {
	setup := newFixture(t)
	setup.server.found = false

	_, err := setup.handler.Execute(context.Background(), command(t, nil, sendtoserver.WithProjectName("Back End")))

	require.NoError(t, err)
	assert.Equal(t, []string{"backend|Back End||"}, setup.server.created)
}

func TestExecute_AsksTheServerToCreateTheProjectWithoutAPatternWhenNoneIsGiven(t *testing.T) {
	setup := newFixture(t)
	setup.server.found = false

	_, err := setup.handler.Execute(context.Background(), command(t, nil))

	require.NoError(t, err)
	assert.Equal(t, []string{"backend|backend||"}, setup.server.created)
}

func TestExecute_FailsWithoutCreatingAProjectWhenTheServerCannotBeAsked(t *testing.T) {
	setup := newFixture(t)
	setup.server.failAt["find"] = errServer

	_, err := setup.handler.Execute(context.Background(), command(t, nil))

	require.ErrorIs(t, err, errServer)
	assert.Equal(t, []string{"find"}, setup.server.calls)
}

func TestExecute_FailsWhenTheProjectCannotBeCreated(t *testing.T) {
	setup := newFixture(t)
	setup.server.found = false
	setup.server.failAt["create"] = errServer

	_, err := setup.handler.Execute(context.Background(), command(t, nil))

	require.ErrorIs(t, err, errServer)
	assert.NotContains(t, setup.server.calls, "open")
}

func TestExecute_UsesTheProjectAnotherRunCreatedFirst(t *testing.T) {
	setup := newFixture(t)
	setup.server.found = false
	setup.server.failAt["create"] = sendtoserver.ErrProjectAlreadyExists

	_, err := setup.handler.Execute(context.Background(), command(t, nil))

	require.NoError(t, err)
	assert.Equal(t, []string{"find", "create", "find", "open", "finalize"}, setup.server.calls)
}

func TestExecute_SaysWhatIsMissingWhenTheTokenMayNotCreateTheProject(t *testing.T) {
	setup := newFixture(t)
	setup.server.found = false
	setup.server.failAt["create"] = sendtoserver.ErrForbidden

	_, err := setup.handler.Execute(context.Background(), command(t, nil))

	require.ErrorIs(t, err, sendtoserver.ErrForbidden)
	assert.Contains(t, err.Error(), "the token may not create the project backend on the server: use an administrator's token with the project_sync scope, or ask an administrator to create it")
	assert.NotContains(t, setup.server.calls, "open")
}

func TestExecute_SaysWhatIsMissingWhenTheTokenMayNotSetTheFirstGate(t *testing.T) {
	setup := newFixture(t)
	setup.server.failAt["adopt"] = sendtoserver.ErrForbidden

	_, err := setup.handler.Execute(context.Background(), command(t, nil, sendtoserver.WithGate(gateOf("code_quality"))))

	require.ErrorIs(t, err, sendtoserver.ErrForbidden)
	assert.Contains(t, err.Error(), "the project backend has no quality gate on the server and the token may not set it: use an administrator's token with the project_sync scope, or ask an administrator to set it")
	assert.NotContains(t, setup.server.calls, "open")
}

func TestExecute_NamesEachFailingStepOnce(t *testing.T) {
	steps := map[string]string{"find": "fetch project", "create": "create project", "adopt": "set quality gate", "open": "open case file", "ingest": "ingest coverage evidence", "finalize": "finalize case file"}
	for failing, text := range steps {
		setup := newFixture(t)
		setup.server.found = failing != "create"
		setup.server.failAt[failing] = errServer

		_, err := setup.handler.Execute(context.Background(), command(t, []evidencedto.Evidence{evidenceOf("coverage", "c")}, sendtoserver.WithGate(gateOf("code_quality"))))

		require.Error(t, err, failing)
		assert.Equal(t, text+": server unavailable", err.Error(), failing)
	}
}

func gateOf(subtype string) sendtoserver.Gate {
	return sendtoserver.Gate{Rules: []sendtoserver.GateRule{{Subtype: subtype, Strategy: "zero_tolerance"}}}
}

func TestExecute_SetsTheGateOfTheConfigurationWhenTheServerHasNone(t *testing.T) {
	setup := newFixture(t)
	gate := gateOf("code_quality")

	_, err := setup.handler.Execute(context.Background(), command(t, nil, sendtoserver.WithGate(gate)))

	require.NoError(t, err)
	assert.Equal(t, []sendtoserver.Gate{gate}, setup.server.adopted)
	assert.Equal(t, []string{"find", "adopt", "open", "finalize"}, setup.server.calls)
}

func TestExecute_ReportsTheGateItSetOnlyWhenItSetOne(t *testing.T) {
	withoutGate := newFixture(t)
	withGate := newFixture(t)
	withGate.server.hasGate = true
	raced := newFixture(t)
	raced.server.failAt["adopt"] = sendtoserver.ErrGateAlreadySet
	gate := sendtoserver.WithGate(gateOf("code_quality"))

	set, err := withoutGate.handler.Execute(context.Background(), command(t, nil, gate))
	require.NoError(t, err)
	existing, err := withGate.handler.Execute(context.Background(), command(t, nil, gate))
	require.NoError(t, err)
	lost, err := raced.handler.Execute(context.Background(), command(t, nil, gate))
	require.NoError(t, err)

	assert.True(t, set.GateAdopted)
	assert.False(t, existing.GateAdopted)
	assert.False(t, lost.GateAdopted)
}

func TestExecute_NeverOverwritesAGateTheServerAlreadyHas(t *testing.T) {
	setup := newFixture(t)
	setup.server.hasGate = true

	_, err := setup.handler.Execute(context.Background(), command(t, nil, sendtoserver.WithGate(gateOf("code_quality"))))

	require.NoError(t, err)
	assert.Empty(t, setup.server.adopted)
}

func TestExecute_SendsNoGateWhenTheConfigurationHasNone(t *testing.T) {
	setup := newFixture(t)

	_, err := setup.handler.Execute(context.Background(), command(t, nil, sendtoserver.WithGate(sendtoserver.Gate{})))

	require.NoError(t, err)
	assert.Empty(t, setup.server.adopted)
	assert.NotContains(t, setup.server.calls, "adopt")
}

func TestExecute_AcceptsAGateAnotherRunSetFirst(t *testing.T) {
	setup := newFixture(t)
	setup.server.failAt["adopt"] = sendtoserver.ErrGateAlreadySet

	_, err := setup.handler.Execute(context.Background(), command(t, nil, sendtoserver.WithGate(gateOf("code_quality"))))

	require.NoError(t, err)
	assert.Contains(t, setup.server.calls, "finalize")
}

func TestExecute_FailsWhenTheGateCannotBeSet(t *testing.T) {
	setup := newFixture(t)
	setup.server.failAt["adopt"] = errServer

	_, err := setup.handler.Execute(context.Background(), command(t, nil, sendtoserver.WithGate(gateOf("code_quality"))))

	require.ErrorIs(t, err, errServer)
	assert.NotContains(t, setup.server.calls, "open")
}

func TestExecute_SaysWhenTheDefaultBranchOfTheServerDiffers(t *testing.T) {
	setup := newFixture(t)
	setup.server.defaultBranch = "master"

	result, err := setup.handler.Execute(context.Background(), command(t, nil, sendtoserver.WithDefaultBranch("main")))

	require.NoError(t, err)
	assert.Equal(t, "master", result.ServerDefaultBranch)
}

func TestExecute_SaysNothingWhenTheDefaultBranchesAgree(t *testing.T) {
	setup := newFixture(t)

	result, err := setup.handler.Execute(context.Background(), command(t, nil, sendtoserver.WithDefaultBranch("main")))

	require.NoError(t, err)
	assert.Empty(t, result.ServerDefaultBranch)
}

func TestExecute_StopsWhenTheCaseFileCannotBeOpened(t *testing.T) {
	setup := newFixture(t)
	setup.server.failAt["open"] = errServer

	_, err := setup.handler.Execute(context.Background(), command(t, []evidencedto.Evidence{evidenceOf("coverage", "c")}))

	require.ErrorIs(t, err, errServer)
	assert.NotContains(t, setup.server.calls, "ingest")
}

func TestExecute_StopsWhenEvidenceCannotBeIngested(t *testing.T) {
	setup := newFixture(t)
	setup.server.failAt["ingest"] = errServer

	_, err := setup.handler.Execute(context.Background(), command(t, []evidencedto.Evidence{evidenceOf("coverage", "c")}))

	require.ErrorIs(t, err, errServer)
	assert.NotContains(t, setup.server.calls, "finalize")
}

func TestExecute_ReturnsNoJudgementWhenTheServerCannotFinalize(t *testing.T) {
	setup := newFixture(t)
	setup.server.failAt["finalize"] = errServer
	workspace := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(workspace, "a.go"), []byte("package a"), 0o600))
	pleading := sendtoserver.Pleading{Number: 7, Title: "t", Petitioner: "a", SourceBranch: "b"}

	result, err := setup.handler.Execute(context.Background(), command(t, nil,
		sendtoserver.WithSourceFiles(workspace, []evidencedto.Finding{{FilePath: "a.go"}}), sendtoserver.WithPleading(pleading)))

	require.ErrorIs(t, err, errServer)
	assert.Equal(t, sendtoserver.Result{}, result)
	assert.NotContains(t, setup.server.calls, "upload")
	assert.NotContains(t, setup.server.calls, "pleading")
}

func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	workspace := t.TempDir()
	for name, content := range files {
		require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(workspace, name)), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(workspace, name), []byte(content), 0o600))
	}
	return workspace
}

func findingsIn(paths ...string) []evidencedto.Finding {
	findings := make([]evidencedto.Finding, 0, len(paths))
	for _, path := range paths {
		findings = append(findings, evidencedto.Finding{FilePath: path})
	}
	return findings
}

func TestExecute_UploadsTheFilesOfTheFindingsOnceIntoTheRunItFinalized(t *testing.T) {
	setup := newFixture(t)
	workspace := writeFiles(t, map[string]string{"a.go": "package a", "b.go": "package b"})

	_, err := setup.handler.Execute(context.Background(), command(t, nil,
		sendtoserver.WithSourceFiles(workspace, findingsIn("a.go", "", "a.go", "missing.go", "b.go"))))

	require.NoError(t, err)
	require.Len(t, setup.server.uploaded, 1)
	assert.Equal(t, []sendtoserver.SourceFile{{Path: "a.go", Content: "package a"}, {Path: "b.go", Content: "package b"}}, setup.server.uploaded[0])
	assert.Equal(t, []string{caseFileID}, setup.server.uploadedTo)
	assert.Contains(t, setup.logs.String(), "skip source upload")
	finalizeAt := slices.Index(setup.server.calls, "finalize")
	uploadAt := slices.Index(setup.server.calls, "upload")
	assert.Less(t, finalizeAt, uploadAt)
}

func TestExecute_SendsOnceTheFilesThatDifferOnlyInHowThePathIsWritten(t *testing.T) {
	setup := newFixture(t)
	workspace := writeFiles(t, map[string]string{"b.go": "package b"})

	_, err := setup.handler.Execute(context.Background(), command(t, nil,
		sendtoserver.WithSourceFiles(workspace, findingsIn("./b.go", "b.go", "x/../b.go"))))

	require.NoError(t, err)
	require.Len(t, setup.server.uploaded, 1)
	assert.Equal(t, []sendtoserver.SourceFile{{Path: "b.go", Content: "package b"}}, setup.server.uploaded[0])
}

func TestExecute_LeavesOutAndSaysTheFilesWhosePathTheServerWouldRefuse(t *testing.T) {
	setup := newFixture(t)
	workspace := writeFiles(t, map[string]string{"a.go": "package a"})

	_, err := setup.handler.Execute(context.Background(), command(t, nil,
		sendtoserver.WithSourceFiles(workspace, findingsIn("a.go", "../outside.go", "/etc/passwd"))))

	require.NoError(t, err)
	require.Len(t, setup.server.uploaded, 1)
	assert.Equal(t, []sendtoserver.SourceFile{{Path: "a.go", Content: "package a"}}, setup.server.uploaded[0])
	assert.Contains(t, setup.logs.String(), "../outside.go")
	assert.Contains(t, setup.logs.String(), "/etc/passwd")
}

func TestExecute_SendsAtMostFiveHundredFilesInARequest(t *testing.T) {
	setup := newFixture(t)
	contents := make(map[string]string, 1200)
	paths := make([]string, 0, 1200)
	for index := 0; index < 1200; index++ {
		name := fmt.Sprintf("f%04d.go", index)
		contents[name] = "x"
		paths = append(paths, name)
	}

	_, err := setup.handler.Execute(context.Background(), command(t, nil,
		sendtoserver.WithSourceFiles(writeFiles(t, contents), findingsIn(paths...))))

	require.NoError(t, err)
	require.Len(t, setup.server.uploaded, 3)
	assert.Len(t, setup.server.uploaded[0], 500)
	assert.Len(t, setup.server.uploaded[1], 500)
	assert.Len(t, setup.server.uploaded[2], 200)
}

func TestExecute_KeepsEachRequestWellUnderTheLimitOfTheServerOnceEncoded(t *testing.T) {
	setup := newFixture(t)
	megabyte := 1 << 20
	workspace := writeFiles(t, map[string]string{
		"a.go": strings.Repeat("a", megabyte+megabyte/2),
		"b.go": strings.Repeat("b", megabyte+megabyte/2),
		"c.go": strings.Repeat("c", megabyte+megabyte/2),
	})

	_, err := setup.handler.Execute(context.Background(), command(t, nil,
		sendtoserver.WithSourceFiles(workspace, findingsIn("a.go", "b.go", "c.go"))))

	require.NoError(t, err)
	require.Len(t, setup.server.uploaded, 2)
	assert.Len(t, setup.server.uploaded[0], 2)
	assert.Len(t, setup.server.uploaded[1], 1)
	for _, batch := range setup.server.uploaded {
		encoded, marshalErr := json.Marshal(map[string]any{"files": batch})
		require.NoError(t, marshalErr)
		assert.Less(t, len(encoded), 5<<20)
	}
}

func TestExecute_CountsWhatTheEscapesAddWhenItMeasuresAFile(t *testing.T) {
	setup := newFixture(t)
	workspace := writeFiles(t, map[string]string{
		"quotes.txt": strings.Repeat(`"`, 3<<20),
		"small.go":   "package small",
	})

	_, err := setup.handler.Execute(context.Background(), command(t, nil,
		sendtoserver.WithSourceFiles(workspace, findingsIn("quotes.txt", "small.go"))))

	require.NoError(t, err)
	require.Len(t, setup.server.uploaded, 1)
	assert.Equal(t, []sendtoserver.SourceFile{{Path: "small.go", Content: "package small"}}, setup.server.uploaded[0])
	assert.Contains(t, setup.logs.String(), "quotes.txt")
}

func TestExecute_LeavesOutAndSaysTheFileThatDoesNotFitInARequestByItself(t *testing.T) {
	setup := newFixture(t)
	workspace := writeFiles(t, map[string]string{
		"huge.txt": strings.Repeat("h", 6<<20),
		"small.go": "package small",
	})

	_, err := setup.handler.Execute(context.Background(), command(t, nil,
		sendtoserver.WithSourceFiles(workspace, findingsIn("huge.txt", "small.go"))))

	require.NoError(t, err)
	require.Len(t, setup.server.uploaded, 1)
	assert.Equal(t, []sendtoserver.SourceFile{{Path: "small.go", Content: "package small"}}, setup.server.uploaded[0])
	assert.Contains(t, setup.logs.String(), "level=WARN")
	assert.Contains(t, setup.logs.String(), "huge.txt")
}

func TestExecute_UploadsNothingWithoutWorkspaceOrFindings(t *testing.T) {
	setup := newFixture(t)
	findings := []evidencedto.Finding{{FilePath: "a.go"}}

	_, err := setup.handler.Execute(context.Background(), command(t, nil, sendtoserver.WithSourceFiles("", findings)))
	require.NoError(t, err)
	_, err = setup.handler.Execute(context.Background(), command(t, nil, sendtoserver.WithSourceFiles(t.TempDir(), nil)))
	require.NoError(t, err)

	assert.NotContains(t, setup.server.calls, "upload")
}

func TestExecute_UploadsNothingWhenNoFindingFileCanBeRead(t *testing.T) {
	setup := newFixture(t)

	_, err := setup.handler.Execute(context.Background(), command(t, nil, sendtoserver.WithSourceFiles(t.TempDir(), []evidencedto.Finding{{FilePath: "gone.go"}})))

	require.NoError(t, err)
	assert.NotContains(t, setup.server.calls, "upload")
}

func TestExecute_OnlyWarnsWithTheReasonOfTheServerWhenTheSourceUploadFails(t *testing.T) {
	setup := newFixture(t)
	setup.server.failAt["upload"] = errServer
	workspace := writeFiles(t, map[string]string{"a.go": "package a"})

	result, err := setup.handler.Execute(context.Background(), command(t, nil, sendtoserver.WithSourceFiles(workspace, findingsIn("a.go"))))

	require.NoError(t, err)
	assert.Equal(t, "pass", result.Judgement.Verdict.Outcome)
	assert.Contains(t, setup.logs.String(), "level=WARN msg=\"source upload failed\"")
	assert.Contains(t, setup.logs.String(), "server unavailable")
}

func TestExecute_KeepsSendingTheNextBatchWhenOneFails(t *testing.T) {
	setup := newFixture(t)
	setup.server.uploadFails = map[int]error{0: errors.New("status 413: request body too large")}
	contents := make(map[string]string, 600)
	paths := make([]string, 0, 600)
	for index := 0; index < 600; index++ {
		name := fmt.Sprintf("f%04d.go", index)
		contents[name] = "x"
		paths = append(paths, name)
	}

	_, err := setup.handler.Execute(context.Background(), command(t, nil,
		sendtoserver.WithSourceFiles(writeFiles(t, contents), findingsIn(paths...))))

	require.NoError(t, err)
	require.Len(t, setup.server.uploaded, 1)
	assert.Len(t, setup.server.uploaded[0], 100)
	assert.Contains(t, setup.logs.String(), "request body too large")
}

func TestExecute_FilesThePleadingAfterTheJudgement(t *testing.T) {
	setup := newFixture(t)
	setup.server.defaultBranch = "trunk"
	pleading := sendtoserver.Pleading{Number: 7, Title: "t", Petitioner: "a", SourceBranch: "b"}

	result, err := setup.handler.Execute(context.Background(), command(t, nil, sendtoserver.WithDefaultBranch("trunk"), sendtoserver.WithPleading(pleading)))

	require.NoError(t, err)
	require.NoError(t, result.PleadingFailure)
	assert.Equal(t, []sendtoserver.PleadingFiling{{
		Project: "backend", Number: 7, Title: "t", Petitioner: "a", SourceBranch: "b", TargetBranch: "trunk", CommitSHA: "abc123", RunBranch: "main",
	}}, setup.server.filings)
}

func TestExecute_FilesThePleadingAgainstTheBranchItWasGiven(t *testing.T) {
	setup := newFixture(t)
	pleading := sendtoserver.Pleading{Number: 7, SourceBranch: "feature", TargetBranch: "release"}

	_, err := setup.handler.Execute(context.Background(), command(t, nil, sendtoserver.WithDefaultBranch("trunk"), sendtoserver.WithPleading(pleading)))

	require.NoError(t, err)
	require.Len(t, setup.server.filings, 1)
	assert.Equal(t, "release", setup.server.filings[0].TargetBranch)
}

func TestExecute_FilesThePleadingAgainstTheDefaultBranchOfTheServerEvenWhenTheConfigurationSaysAnother(t *testing.T) {
	setup := newFixture(t)
	setup.server.defaultBranch = "other"
	pleading := sendtoserver.Pleading{Number: 7, SourceBranch: "feature"}

	_, err := setup.handler.Execute(context.Background(), command(t, nil, sendtoserver.WithDefaultBranch("trunk"), sendtoserver.WithPleading(pleading)))

	require.NoError(t, err)
	require.Len(t, setup.server.filings, 1)
	assert.Equal(t, "other", setup.server.filings[0].TargetBranch)
}

func TestExecute_FilesThePleadingAgainstTheDefaultBranchOfTheServerWhenTheConfigurationHasNone(t *testing.T) {
	setup := newFixture(t)
	setup.server.defaultBranch = "other"

	_, err := setup.handler.Execute(context.Background(), command(t, nil, sendtoserver.WithPleading(sendtoserver.Pleading{Number: 7, SourceBranch: "feature"})))

	require.NoError(t, err)
	require.Len(t, setup.server.filings, 1)
	assert.Equal(t, "other", setup.server.filings[0].TargetBranch)
}

func TestExecute_DoesNotFileAPleadingWithoutOne(t *testing.T) {
	setup := newFixture(t)

	_, err := setup.handler.Execute(context.Background(), command(t, nil))

	require.NoError(t, err)
	assert.NotContains(t, setup.server.calls, "pleading")
}

func TestExecute_ReturnsAPleadingFailureWithoutFailing(t *testing.T) {
	setup := newFixture(t)
	setup.server.failAt["pleading"] = errServer

	result, err := setup.handler.Execute(context.Background(), command(t, nil, sendtoserver.WithPleading(sendtoserver.Pleading{Number: 7})))

	require.NoError(t, err)
	require.ErrorIs(t, result.PleadingFailure, errServer)
	assert.Equal(t, "pass", result.Judgement.Verdict.Outcome)
}

func TestNewHandler_RejectsMissingCollaborators(t *testing.T) {
	assert.Panics(t, func() { sendtoserver.NewHandler(nil, directoryReader{}) })
	assert.Panics(t, func() { sendtoserver.NewHandler(newFakeServer(), nil) })
}
