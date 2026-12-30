package judgeworkspace_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/declaredworkspace"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	parsefind "github.com/usegavel/gavel/core/casefile/application/parsefindings"
	"github.com/usegavel/gavel/core/casefile/application/reportchecks"
	"github.com/usegavel/gavel/core/casefile/application/storedverdicts"
)

func plainWorkspace(t *testing.T) string {
	t.Helper()
	workspace := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, "plain"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(workspace, "plain", "x.go"), []byte("x\n"), 0o644))
	return workspace
}

func theProject(name string) declaredworkspace.Project {
	return declaredworkspace.Project{Name: name, Key: name, ID: coreProjectID, TargetPattern: "//...", DefaultBranch: "main"}
}

func (setup *fixture) declare(t *testing.T, projects ...declaredworkspace.Project) {
	t.Helper()
	for index := range projects {
		saved := newTestProject(t, setup.projects)
		projects[index].ID = saved.ID().String()
	}
	setup.registrar.view.Projects = projects
}

func TestExecute_ATargetFileThatNoAnalyzerLooksAtIsNamedNotJudged(t *testing.T) {
	setup := newFixture(t)
	setup.deps.TargetResolver = &ownerResolver{owner: "//plain:f"}
	setup.registrar.view.Projects = []declaredworkspace.Project{theProject("api-gateway")}

	_, err := setup.execute(t, plainWorkspace(t), judgeworkspace.WithTargetFile("plain/x.go"))

	var nobody judgeworkspace.NobodyAnalysesFileError
	require.ErrorAs(t, err, &nobody)
	assert.Equal(t, "plain/x.go", nobody.File)
	assert.Equal(t, []string{"api-gateway"}, nobody.Projects)
	assert.Equal(t, "No analyzer of api-gateway looks at plain/x.go: no finding is not a clean file.", nobody.Error())
	assert.NotContains(t, err.Error(), "at least one evidence")
	assert.Empty(t, setup.verdicts.saved)
}

func TestExecute_AProjectWhereNobodyLooksIsSkippedLikeAnExcludedOne(t *testing.T) {
	setup := newFixture(t)
	setup.deps.TargetResolver = &ownerResolver{owner: "//plain:f"}
	setup.registrar.view.Projects = []declaredworkspace.Project{theProject("api-gateway"), theProject("web")}

	_, err := setup.execute(t, plainWorkspace(t), judgeworkspace.WithTargetFile("plain/x.go"))

	var nobody judgeworkspace.NobodyAnalysesFileError
	require.ErrorAs(t, err, &nobody)
	assert.Equal(t, []string{"api-gateway", "web"}, nobody.Projects)
	assert.Equal(t, "No analyzer of api-gateway, web looks at plain/x.go: no finding is not a clean file.", nobody.Error())
}

type looksOnlyWhenToldTools struct{}

func (looksOnlyWhenToldTools) CollectFindings(_ context.Context, _ string, _ []string, selection map[string][]string, _ []string) (collectevidence.FindingsRun, error) {
	if len(selection) == 0 {
		return collectevidence.FindingsRun{}, nil
	}
	return collectevidence.FindingsRun{Reports: []collectevidence.FindingsReport{{Source: "sarif", Data: []byte("{}")}}}, nil
}

type noFindings struct{}

func (noFindings) Parse(context.Context, []byte) ([]parsefind.Parsed, error) { return nil, nil }

func TestExecute_TheProjectsWhereAnAnalyzerLooksAreJudgedAndTheOthersAreSkipped(t *testing.T) {
	setup := newFixture(t)
	setup.deps.TargetResolver = &ownerResolver{owner: "//plain:f"}
	setup.deps.Collect = collectevidence.NewHandler(looksOnlyWhenToldTools{}, nil, nil, parsefind.NewHandler(map[string]parsefind.Parser{"sarif": noFindings{}}), nil, nil)
	looks := theProject("web")
	looks.ToolSelection = map[string][]string{"go": {"golangci-lint"}}
	setup.declare(t, looks)
	setup.registrar.view.Projects = append([]declaredworkspace.Project{theProject("api-gateway")}, setup.registrar.view.Projects...)

	result, err := setup.execute(t, plainWorkspace(t), judgeworkspace.WithTargetFile("plain/x.go"))

	require.NoError(t, err)
	require.Len(t, result.Projects, 1)
	assert.Equal(t, "web", result.Projects[0].Name)
}

func TestExecute_AgainstAServerNothingIsSentWhenNobodyLooks(t *testing.T) {
	setup := newFixture(t)
	setup.deps.TargetResolver = &ownerResolver{owner: "//plain:f"}
	setup.registrar.view.ServerURL = "https://gavel.example.com"
	setup.deps.Connector = func(string, string, string) (judgeworkspace.RemoteServer, error) { return &scriptedServer{}, nil }
	setup.registrar.view.Projects = []declaredworkspace.Project{theProject("api-gateway")}

	_, err := setup.execute(t, plainWorkspace(t), judgeworkspace.WithTargetFile("plain/x.go"))

	var nobody judgeworkspace.NobodyAnalysesFileError
	require.ErrorAs(t, err, &nobody)
}

func TestExecute_AWholeProjectWithNothingCollectedSaysToEnableToolsForIt(t *testing.T) {
	setup := newFixture(t)
	setup.registrar.view.Projects = []declaredworkspace.Project{theProject("api-gateway")}

	result, err := setup.execute(t, t.TempDir())

	require.NoError(t, err)
	require.Len(t, result.Projects, 1)
	assert.True(t, result.Unapproved())
	require.Len(t, result.Projects[0].Notes(), 1)
	assert.Equal(t, "Project api-gateway was not judged: no analyzer and no test produced anything, so there is nothing to judge: enable tools for it in gavel.yaml.", result.Projects[0].Notes()[0].Text())
}

func TestExecute_ToolsThatFailedAreARunWithEvidence(t *testing.T) {
	setup := newFixture(t)
	setup.deps.Collect = collectevidence.NewHandler(unanalyzedTools{}, nil, nil, parsefind.NewHandler(map[string]parsefind.Parser{"sarif": noFindings{}}), nil, nil)
	setup.declare(t, theProject("api-gateway"))

	result, err := setup.execute(t, t.TempDir())

	require.NoError(t, err)
	require.Len(t, result.Projects, 1)
}

type unanalyzedTools struct{}

func (unanalyzedTools) CollectFindings(context.Context, string, []string, map[string][]string, []string) (collectevidence.FindingsRun, error) {
	return collectevidence.FindingsRun{Unreported: []string{"golangci-lint"}}, nil
}

func TestExecute_AJudgmentThatStopsLeavesNoEarlierVerdictOfItsProjects(t *testing.T) {
	setup := newFixture(t)
	setup.deps.Collect = collectevidence.NewHandler(failsForTarget{target: "//...", err: workspaceProblemError{reason: "bazel was not found in the PATH"}}, nil, nil, parsefind.NewHandler(map[string]parsefind.Parser{"sarif": noFindings{}}), nil, nil)
	setup.declare(t, theProject("api-gateway"))
	setup.registrar.declared = []string{"api-gateway"}

	_, err := setup.execute(t, plainWorkspace(t))

	require.ErrorContains(t, err, "bazel was not found in the PATH")
	assert.Equal(t, [][]string{{"api-gateway"}}, setup.verdicts.forgotten)
	assert.Empty(t, setup.verdicts.finished, "the run did not finish")
	assert.Empty(t, setup.verdicts.saved)
}

func TestExecute_ARunThatStoresNothingForgetsNothing(t *testing.T) {
	for name, option := range map[string]judgeworkspace.CommandOption{
		"dry run":       judgeworkspace.DryRun(),
		"findings only": judgeworkspace.FindingsOnly(),
	} {
		t.Run(name, func(t *testing.T) {
			setup := newFixture(t)
			setup.declare(t, theProject("api-gateway"))

			_, err := setup.execute(t, plainWorkspace(t), option)

			require.NoError(t, err)
			assert.Empty(t, setup.verdicts.forgotten)
			assert.Empty(t, setup.verdicts.left)
			assert.Empty(t, setup.verdicts.finished)
		})
	}
}

type unjudgeableProjectError struct{ reason string }

func (e unjudgeableProjectError) Error() string  { return e.reason }
func (e unjudgeableProjectError) Detail() string { return "bazel build --aspects=x" }

type workspaceProblemError struct{ reason string }

func (e workspaceProblemError) Error() string        { return e.reason }
func (e workspaceProblemError) OfTheWorkspace() bool { return true }

type failsForTarget struct {
	target string
	err    error
}

func (f failsForTarget) CollectFindings(_ context.Context, _ string, targets []string, _ map[string][]string, _ []string) (collectevidence.FindingsRun, error) {
	if slices.Contains(targets, f.target) {
		return collectevidence.FindingsRun{}, f.err
	}
	return collectevidence.FindingsRun{Reports: []collectevidence.FindingsReport{{Source: "sarif", Data: []byte("{}")}}}, nil
}

func twoProjectsOneOfWhichCannotBeJudged(t *testing.T, cause error) *fixture {
	t.Helper()
	setup := newFixture(t)
	setup.deps.Collect = collectevidence.NewHandler(failsForTarget{target: "//b/...", err: cause}, nil, nil, parsefind.NewHandler(map[string]parsefind.Parser{"sarif": noFindings{}}), nil, nil)
	first := theProject("a")
	first.TargetPattern = "//a/..."
	second := theProject("b")
	second.TargetPattern = "//b/..."
	setup.declare(t, first)
	setup.registrar.view.Projects = append(setup.registrar.view.Projects, second)
	return setup
}

func TestExecute_AProjectThatCannotBeJudgedFailsAndTheOthersAreJudgedAndStored(t *testing.T) {
	cause := fmt.Errorf("findings: run analysis: %w", unjudgeableProjectError{reason: "no target matches //b/...: check the pattern of the project in gavel.yaml"})
	setup := twoProjectsOneOfWhichCannotBeJudged(t, cause)

	result, err := setup.execute(t, t.TempDir())

	require.NoError(t, err)
	require.Len(t, result.Projects, 2)
	judged, unjudged := result.Projects[0], result.Projects[1]
	assert.Equal(t, "a", judged.Name)
	assert.True(t, finalize.Approves(judged.Verdict), "the others are judged as always")
	assert.Equal(t, "b", unjudged.Name)
	assert.Equal(t, "fail", unjudged.Verdict)
	assert.Empty(t, unjudged.Rulings)
	assert.Equal(t, "no target matches //b/...: check the pattern of the project in gavel.yaml", unjudged.NotJudged)
	require.Len(t, unjudged.Notes(), 1)
	assert.Equal(t, judgeworkspace.NoteNotJudged, unjudged.Notes()[0].Code())
	assert.Equal(t, "Project b was not judged: no target matches //b/...: check the pattern of the project in gavel.yaml.", unjudged.Notes()[0].Text())
	assert.True(t, result.Unapproved())
	require.Len(t, setup.verdicts.saved, 1)
	stored := setup.verdicts.saved[0]
	require.Len(t, stored, 2, "its verdict is stored too, so a report cannot publish a pass that leaves it out")
	assert.Equal(t, "fail", stored[1].Outcome)
	assert.Equal(t, "not_judged", stored[1].Notes[0].Code)
}

func TestExecute_AnyFailureOfOneProjectLeavesTheOthersJudged(t *testing.T) {
	setup := twoProjectsOneOfWhichCannotBeJudged(t, errors.New("query the targets of //b/...: exit status 7"))

	result, err := setup.execute(t, t.TempDir())

	require.NoError(t, err)
	require.Len(t, result.Projects, 2)
	assert.True(t, finalize.Approves(result.Projects[0].Verdict))
	assert.Contains(t, result.Projects[1].NotJudged, "query the targets of //b/...: exit status 7")
}

func TestExecute_TheOnlyProjectThatCannotBeJudgedIsAFailedResultToo(t *testing.T) {
	setup := newFixture(t)
	setup.deps.Collect = collectevidence.NewHandler(failsForTarget{target: "//...", err: unjudgeableProjectError{reason: "no target matches //...: check the pattern"}}, nil, nil, parsefind.NewHandler(map[string]parsefind.Parser{"sarif": noFindings{}}), nil, nil)
	setup.declare(t, theProject("a"))

	result, err := setup.execute(t, t.TempDir())

	require.NoError(t, err)
	require.Len(t, result.Projects, 1)
	assert.Equal(t, "fail", result.Projects[0].Verdict)
	assert.True(t, result.Unapproved())
}

func TestExecute_WhatIsNotOfAProjectStillStopsEverythingBeforeAnythingIsStored(t *testing.T) {
	setup := twoProjectsOneOfWhichCannotBeJudged(t, workspaceProblemError{reason: "bazel was not found in the PATH"})

	_, err := setup.execute(t, t.TempDir())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "bazel was not found in the PATH")
	assert.Empty(t, setup.verdicts.saved)
}

type storedAsLoaded struct{ verdicts []storedverdicts.Verdict }

func (s storedAsLoaded) Forget(context.Context, string, []string) error { return nil }

func (s storedAsLoaded) Leave(context.Context, string, []storedverdicts.Unfinished) error { return nil }

func (s storedAsLoaded) Finish(context.Context, string, []storedverdicts.Unfinished) error {
	return nil
}

func (s storedAsLoaded) Unfinished(context.Context, string) ([]storedverdicts.Unfinished, error) {
	return nil, nil
}

func (s storedAsLoaded) Save(context.Context, string, []storedverdicts.Verdict) error { return nil }

func (s storedAsLoaded) Load(context.Context, string) (storedverdicts.Loaded, error) {
	return storedverdicts.Loaded{Verdicts: s.verdicts}, nil
}

type capturingPublisher struct{ report reportchecks.Report }

func (p *capturingPublisher) Publish(_ context.Context, report reportchecks.Report) (reportchecks.Published, error) {
	p.report = report
	return reportchecks.Published{}, nil
}

func (p *capturingPublisher) UpsertComment(context.Context, int, reportchecks.Report) error {
	return nil
}

type silentReport struct{}

func (silentReport) Skipped(string) error { return nil }

func TestExecute_AReportOfAWorkspaceWithAProjectThatWasNotJudgedIsAFailureThatNamesBoth(t *testing.T) {
	setup := twoProjectsOneOfWhichCannotBeJudged(t, unjudgeableProjectError{reason: "no target matches //b/...: check the pattern of the project in gavel.yaml"})
	_, err := setup.execute(t, t.TempDir(), judgeworkspace.WithBranch("feature"))
	require.NoError(t, err)
	require.Len(t, setup.verdicts.saved, 1)
	stored := setup.verdicts.saved[0]
	require.Len(t, stored, 2)
	assert.Equal(t, stored[0].CommitSHA, stored[1].CommitSHA)
	assert.Equal(t, stored[0].Branch, stored[1].Branch)
	assert.Equal(t, stored[0].StartedAt, stored[1].StartedAt)
	publisher := &capturingPublisher{}
	command, err := reportchecks.NewCommand("/ws")
	require.NoError(t, err)

	reported, err := reportchecks.NewHandler(storedAsLoaded{verdicts: stored}, publisher).Execute(context.Background(), command, silentReport{})

	require.NoError(t, err)
	assert.False(t, reported.Passed)
	assert.Equal(t, reportchecks.ConclusionFailure, publisher.report.Conclusion)
	require.Len(t, publisher.report.Projects, 2)
	assert.Equal(t, "b", publisher.report.Projects[1].Name)
	require.Len(t, publisher.report.Projects[1].Notes, 1)
	assert.Equal(t, "not_judged", publisher.report.Projects[1].Notes[0].Code)
}

type testsOnly struct {
	outcome collectevidence.TestOutcome
	failed  []string
}

func (t testsOnly) CollectCoverage(context.Context, string, []string, []string, collectevidence.CoverageOptions) (collectevidence.CoverageResult, error) {
	return collectevidence.CoverageResult{Tests: t.outcome, FailedTests: t.failed}, nil
}

func aProjectWithoutToolsWhoseTestsRan(t *testing.T, ran testsOnly) *fixture {
	t.Helper()
	setup := newFixture(t)
	setup.deps.Collect = collectevidence.NewHandler(nil, ran, nil, nil, nil, nil)
	setup.declare(t, theProject("free"))
	return setup
}

func TestExecute_AProjectWithoutToolsWhoseTestsPassedIsJudgedByItsTests(t *testing.T) {
	setup := aProjectWithoutToolsWhoseTestsRan(t, testsOnly{outcome: collectevidence.TestsPassed})

	result, err := setup.execute(t, t.TempDir())

	require.NoError(t, err)
	require.Len(t, result.Projects, 1)
	assert.True(t, result.Projects[0].Judged(), result.Projects[0].NotJudged)
	assert.True(t, finalize.Approves(result.Projects[0].Verdict))
	assert.False(t, result.Unapproved())
}

func TestExecute_AProjectWithoutToolsWhoseTestFailedFailsNamingTheTest(t *testing.T) {
	setup := aProjectWithoutToolsWhoseTestsRan(t, testsOnly{outcome: collectevidence.TestsFailed, failed: []string{"//src/test:parser_test"}})

	result, err := setup.execute(t, t.TempDir())

	require.NoError(t, err)
	require.Len(t, result.Projects, 1)
	assert.True(t, result.Projects[0].Judged(), result.Projects[0].NotJudged)
	assert.True(t, result.Unapproved())
	detail := make([]string, 0, len(result.Projects[0].Rulings))
	for _, ruling := range result.Projects[0].Rulings {
		detail = append(detail, ruling.Detail)
	}
	assert.Contains(t, strings.Join(detail, "\n"), "//src/test:parser_test")
}

func TestExecute_AProjectWithoutToolsInALintIsSkippedSayingSoAndDoesNotFailTheRun(t *testing.T) {
	setup := newFixture(t)
	setup.declare(t, theProject("free"))

	result, err := setup.execute(t, t.TempDir(), judgeworkspace.FindingsOnly())

	require.NoError(t, err)
	assert.Empty(t, result.Projects)
	assert.False(t, result.Unapproved())
	require.Len(t, setup.progress.skipped, 1)
	assert.Contains(t, setup.progress.skipped[0], "free")
	assert.Contains(t, setup.progress.skipped[0], "gavel judge")
	require.Len(t, result.Skipped, 1)
	assert.Equal(t, "free", result.Skipped[0].Name)
	assert.Contains(t, result.Skipped[0].Reason, "gavel judge")
}
