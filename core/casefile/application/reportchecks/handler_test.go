package reportchecks_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/reportchecks"
	"github.com/usegavel/gavel/core/casefile/application/storedverdicts"
)

type fakePublisher struct {
	calls      []string
	published  reportchecks.Report
	result     reportchecks.Published
	publishErr error
	commentPR  int
	commentErr error
	commented  reportchecks.Report
}

func (f *fakePublisher) Publish(_ context.Context, report reportchecks.Report) (reportchecks.Published, error) {
	f.calls = append(f.calls, "publish")
	f.published = report
	return f.result, f.publishErr
}

func (f *fakePublisher) UpsertComment(_ context.Context, prNumber int, report reportchecks.Report) error {
	f.calls = append(f.calls, "comment")
	f.commentPR = prNumber
	f.commented = report
	return f.commentErr
}

type fakeVerdicts struct {
	loaded     storedverdicts.Loaded
	err        error
	asked      string
	unfinished []storedverdicts.Unfinished
	markedErr  error
}

func (f *fakeVerdicts) Forget(context.Context, string, []string) error { return nil }

func (f *fakeVerdicts) Leave(context.Context, string, []storedverdicts.Unfinished) error { return nil }

func (f *fakeVerdicts) Finish(context.Context, string, []storedverdicts.Unfinished) error {
	return nil
}

func (f *fakeVerdicts) Unfinished(context.Context, string) ([]storedverdicts.Unfinished, error) {
	return f.unfinished, f.markedErr
}

func (f *fakeVerdicts) Save(context.Context, string, []storedverdicts.Verdict) error { return nil }

func (f *fakeVerdicts) Load(_ context.Context, workspace string) (storedverdicts.Loaded, error) {
	f.asked = workspace
	return f.loaded, f.err
}

type recordingProgress struct {
	skipped []string
	err     error
}

func (r *recordingProgress) Skipped(location string) error {
	r.skipped = append(r.skipped, location)
	return r.err
}

var morning = time.Date(2026, 7, 4, 10, 0, 0, 0, time.UTC)

func passed(name, commit string) storedverdicts.Verdict {
	return storedverdicts.Verdict{Name: name, Outcome: "pass", CommitSHA: commit, StartedAt: morning}
}

func failed(name, commit string) storedverdicts.Verdict {
	return storedverdicts.Verdict{Name: name, Outcome: "fail", CommitSHA: commit, StartedAt: morning}
}

type fixture struct {
	verdicts  *fakeVerdicts
	publisher *fakePublisher
	progress  *recordingProgress
	handler   *reportchecks.Handler
}

func newFixture(verdicts ...storedverdicts.Verdict) fixture {
	store := &fakeVerdicts{loaded: storedverdicts.Loaded{Verdicts: verdicts}}
	publisher := &fakePublisher{result: reportchecks.Published{CheckRunID: 42, URL: "https://github.test/runs/42"}}
	return fixture{verdicts: store, publisher: publisher, progress: &recordingProgress{}, handler: reportchecks.NewHandler(store, publisher)}
}

func (f fixture) run(t *testing.T, opts ...reportchecks.CommandOption) (reportchecks.Result, error) {
	t.Helper()
	cmd, err := reportchecks.NewCommand("/repo", opts...)
	require.NoError(t, err)
	result, err := f.handler.Execute(context.Background(), cmd, f.progress)
	if err != nil {
		return result, fmt.Errorf("execute: %w", err)
	}
	return result, nil
}

func TestHandler_PublishesTheReportOfTheStoredVerdictsAndReturnsItsURL(t *testing.T) {
	setup := newFixture(failed("core", "abc123"))
	setup.verdicts.loaded.Verdicts[0].Findings = []storedverdicts.Finding{{Severity: "error", FilePath: "a.go", Line: 3, Message: "boom", Status: "new"}}

	result, err := setup.run(t)

	require.NoError(t, err)
	assert.Equal(t, "https://github.test/runs/42", result.URL)
	assert.Equal(t, 1, result.Projects)
	assert.Equal(t, "/repo", setup.verdicts.asked)
	assert.Equal(t, []string{"publish"}, setup.publisher.calls)
	assert.Equal(t, reportchecks.ConclusionFailure, setup.publisher.published.Conclusion)
	assert.Equal(t, "abc123", setup.publisher.published.HeadSHA)
	assert.Equal(t, []reportchecks.Finding{{Path: "a.go", Line: 3, Severity: "error", Message: "boom"}}, setup.publisher.published.Findings)
}

func TestHandler_UpdatesTheCommentAfterPublishingWhenThereIsAPullRequest(t *testing.T) {
	setup := newFixture(passed("core", "abc123"))

	_, err := setup.run(t, reportchecks.WithPullRequest(7))

	require.NoError(t, err)
	assert.Equal(t, []string{"publish", "comment"}, setup.publisher.calls)
	assert.Equal(t, 7, setup.publisher.commentPR)
	assert.Equal(t, setup.publisher.published, setup.publisher.commented)
}

func TestHandler_DoesNotCommentWithoutAPullRequest(t *testing.T) {
	setup := newFixture(passed("core", "abc123"))

	_, err := setup.run(t)

	require.NoError(t, err)
	assert.Equal(t, []string{"publish"}, setup.publisher.calls)
}

func TestHandler_DoesNotCommentWhenPublishingFails(t *testing.T) {
	errDown := errors.New("down")
	setup := newFixture(passed("core", "abc123"))
	setup.publisher.publishErr = errDown

	_, err := setup.run(t, reportchecks.WithPullRequest(7))

	require.ErrorIs(t, err, errDown)
	assert.Equal(t, []string{"publish"}, setup.publisher.calls)
}

func TestHandler_ReturnsTheCommentError(t *testing.T) {
	errDown := errors.New("comment down")
	setup := newFixture(passed("core", "abc123"))
	setup.publisher.commentErr = errDown

	_, err := setup.run(t, reportchecks.WithPullRequest(7))

	require.ErrorIs(t, err, errDown)
}

func TestHandler_SaysThereIsNothingToReportWhenNothingWasJudged(t *testing.T) {
	setup := newFixture()
	setup.verdicts.err = storedverdicts.ErrNoResults

	_, err := setup.run(t)

	require.ErrorIs(t, err, reportchecks.ErrNothingToReport)
	assert.Empty(t, setup.publisher.calls)
}

func TestHandler_ReturnsTheErrorOfTheStoreThatIsNotTheAbsenceOfResults(t *testing.T) {
	errDisk := errors.New("disk")
	setup := newFixture()
	setup.verdicts.err = errDisk

	_, err := setup.run(t)

	require.ErrorIs(t, err, errDisk)
	assert.Empty(t, setup.publisher.calls)
}

func TestHandler_ReportsTheVerdictsThatCouldNotBeReadAndFailsTheCheck(t *testing.T) {
	setup := newFixture(passed("core", "c1"))
	setup.verdicts.loaded.Unreadable = []storedverdicts.Unreadable{{Project: "web", Location: "/repo/.gavel/results/web/verdict.json"}}

	_, err := setup.run(t)

	require.NoError(t, err)
	assert.Equal(t, []string{"/repo/.gavel/results/web/verdict.json"}, setup.progress.skipped)
	assert.Equal(t, reportchecks.ConclusionFailure, setup.publisher.published.Conclusion)
	assert.Equal(t, []string{"web"}, setup.publisher.published.Unreadable)
}

func TestHandler_ReportsTheUnreadableVerdictsEvenWhenNoneCouldBeRead(t *testing.T) {
	setup := newFixture()
	setup.verdicts.err = storedverdicts.ErrNoResults
	setup.verdicts.loaded.Unreadable = []storedverdicts.Unreadable{{Project: "web", Location: "w"}}

	_, err := setup.run(t, reportchecks.WithCommit("c1"))

	require.NoError(t, err)
	assert.Equal(t, reportchecks.ConclusionFailure, setup.publisher.published.Conclusion)
	assert.Equal(t, 0, len(setup.publisher.published.Projects))
}

func TestHandler_StopsWhenTheInterfaceCannotSayWhatWasSkipped(t *testing.T) {
	errWrite := errors.New("write failed")
	setup := newFixture(passed("core", "c1"))
	setup.verdicts.loaded.Unreadable = []storedverdicts.Unreadable{{Project: "web", Location: "w"}}
	setup.progress.err = errWrite

	_, err := setup.run(t)

	require.ErrorIs(t, err, errWrite)
	assert.Empty(t, setup.publisher.calls)
}

func TestHandler_ReportsTheProjectAskedAndIgnoresTheUnreadableVerdictOfAnother(t *testing.T) {
	setup := newFixture(passed("core", "c1"), failed("web", "c1"))
	setup.verdicts.loaded.Unreadable = []storedverdicts.Unreadable{{Project: "api", Location: "a"}}

	result, err := setup.run(t, reportchecks.WithProject("core"))

	require.NoError(t, err)
	assert.Equal(t, 1, result.Projects)
	assert.Equal(t, reportchecks.ConclusionSuccess, setup.publisher.published.Conclusion)
	assert.Empty(t, setup.publisher.published.Unreadable)
}

func TestHandler_FailsTheCheckOfTheProjectAskedWhoseVerdictCannotBeRead(t *testing.T) {
	setup := newFixture(passed("core", "c1"))
	setup.verdicts.loaded.Unreadable = []storedverdicts.Unreadable{{Project: "payments/api", Location: "p"}}

	_, err := setup.run(t, reportchecks.WithProject("payments/api"), reportchecks.WithCommit("c1"))

	require.NoError(t, err)
	assert.Equal(t, reportchecks.ConclusionFailure, setup.publisher.published.Conclusion)
	assert.Equal(t, []string{"payments/api"}, setup.publisher.published.Unreadable)
}

func TestHandler_SaysThereIsNoVerdictForTheProjectAsked(t *testing.T) {
	setup := newFixture(passed("core", "c1"))

	_, err := setup.run(t, reportchecks.WithProject("ghost"))

	var missing reportchecks.NoVerdictForProjectError
	require.ErrorAs(t, err, &missing)
	assert.Equal(t, "ghost", missing.Project)
	require.EqualError(t, missing, `no cached verdict for project "ghost"`)
	assert.Empty(t, setup.publisher.calls)
}

func TestHandler_ReportsOnlyTheCommitOfTheNewestRun(t *testing.T) {
	old := failed("old", "c0")
	old.StartedAt = morning.Add(-time.Hour)
	core := failed("core", "c1")
	cli := passed("cli", "c1")
	cli.StartedAt = morning.Add(7 * time.Second)
	setup := newFixture(old, core, cli)

	result, err := setup.run(t)

	require.NoError(t, err)
	assert.Equal(t, 2, result.Projects)
	assert.Equal(t, "c1", setup.publisher.published.HeadSHA)
	assert.Equal(t, reportchecks.ConclusionFailure, setup.publisher.published.Conclusion)
	names := make([]string, 0, len(setup.publisher.published.Projects))
	for _, each := range setup.publisher.published.Projects {
		names = append(names, each.Name)
	}
	assert.Equal(t, []string{"core", "cli"}, names)
}

func TestHandler_AttachesTheCheckToTheCommitGivenInsteadOfTheOneJudged(t *testing.T) {
	setup := newFixture(passed("core", "cafebabe"))

	_, err := setup.run(t, reportchecks.WithCommit("override"))

	require.NoError(t, err)
	assert.Equal(t, "override", setup.publisher.published.HeadSHA)
}

func TestHandler_RefusesToPublishWithoutACommit(t *testing.T) {
	setup := newFixture(passed("core", ""))

	_, err := setup.run(t)

	require.ErrorIs(t, err, reportchecks.ErrNoCommit)
	assert.Empty(t, setup.publisher.calls)
}

func TestHandler_NamesTheCheckGavelUnlessAskedOtherwise(t *testing.T) {
	setup := newFixture(passed("core", "c1"))

	_, err := setup.run(t)
	require.NoError(t, err)
	assert.Equal(t, "gavel", setup.publisher.published.Name)

	_, err = setup.run(t, reportchecks.WithCheckName("ci/gavel"))
	require.NoError(t, err)
	assert.Equal(t, "ci/gavel", setup.publisher.published.Name)
}

func TestHandler_SummarisesEachProjectAndTheViolationsOfTheArchitecture(t *testing.T) {
	coverage := 94.6
	core := passed("core", "c1")
	core.CoveragePercent = &coverage
	core.Delta = &storedverdicts.Delta{HasPrevious: true, NewCount: 0, FixedCount: 2}
	core.Compared = true
	web := failed("web", "c1")
	web.Delta = &storedverdicts.Delta{HasPrevious: true, NewCount: 3}
	web.Compared = true
	web.Violations = []storedverdicts.Violation{{Rule: "deny", SourcePkg: "web/a", TargetPkg: "web/b", Message: "forbidden import", Status: "new"}}
	setup := newFixture(core, web)

	_, err := setup.run(t)

	require.NoError(t, err)
	assert.Equal(t, []reportchecks.Project{
		{Name: "core", Passed: true, New: 0, Fixed: 2, Compared: true, Coverage: &coverage},
		{Name: "web", Passed: false, New: 3, Compared: true},
	}, setup.publisher.published.Projects)
	assert.Equal(t, []reportchecks.Violation{{Rule: "deny", SourcePkg: "web/a", TargetPkg: "web/b", Message: "forbidden import"}}, setup.publisher.published.Violations)
}

func TestHandler_AViolationTheBaselineAlreadyAcceptsIsNotReported(t *testing.T) {
	web := failed("web", "c1")
	web.Violations = []storedverdicts.Violation{
		{Rule: "deny", SourcePkg: "web/a", TargetPkg: "web/b", Message: "accepted", Status: storedverdicts.StatusExisting},
		{Rule: "deny", SourcePkg: "web/c", TargetPkg: "web/d", Message: "forbidden import", Status: storedverdicts.StatusNew},
		{Rule: "deny", SourcePkg: "web/e", TargetPkg: "web/f", Message: "no baseline to compare with"},
	}
	setup := newFixture(web)

	_, err := setup.run(t)

	require.NoError(t, err)
	assert.Equal(t, []reportchecks.Violation{
		{Rule: "deny", SourcePkg: "web/c", TargetPkg: "web/d", Message: "forbidden import"},
		{Rule: "deny", SourcePkg: "web/e", TargetPkg: "web/f", Message: "no baseline to compare with"},
	}, setup.publisher.published.Violations)
}

func TestHandler_WithoutABaselineEveryFindingCountsAsNewAndTheReportSaysThereWasNothingToCompare(t *testing.T) {
	first := failed("web", "c1")
	first.Findings = []storedverdicts.Finding{
		{Severity: "error", FilePath: "a.go", Line: 1},
		{Severity: "error", FilePath: "b.go", Line: 2},
		{Severity: "warning", FilePath: "c.go", Line: 3},
	}
	setup := newFixture(first)

	_, err := setup.run(t)

	require.NoError(t, err)
	assert.Equal(t, []reportchecks.Project{{Name: "web", Passed: false, New: 3, Compared: false}}, setup.publisher.published.Projects)
	assert.Len(t, setup.publisher.published.Findings, 3)
}

func TestHandler_NewOnlyLeavesOutTheFindingsAlreadyAccepted(t *testing.T) {
	core := failed("core", "c1")
	core.Findings = []storedverdicts.Finding{
		{Severity: "error", FilePath: "a.go", Line: 1, Status: "new"},
		{Severity: "error", FilePath: "b.go", Line: 2, Status: "existing"},
		{Severity: "error", FilePath: "c.go", Line: 3, Status: ""},
	}
	setup := newFixture(core)

	_, err := setup.run(t, reportchecks.OnlyNew())
	require.NoError(t, err)
	paths := make([]string, 0, len(setup.publisher.published.Findings))
	for _, each := range setup.publisher.published.Findings {
		paths = append(paths, each.Path)
	}
	assert.Equal(t, []string{"a.go", "c.go"}, paths, "no-baseline findings must survive new-only")

	_, err = setup.run(t)
	require.NoError(t, err)
	assert.Len(t, setup.publisher.published.Findings, 3)
}

func TestHandler_CarriesWhatTheFindingSaysToThePublisher(t *testing.T) {
	core := failed("core", "c1")
	core.Findings = []storedverdicts.Finding{
		{Tool: "golangci-lint", RuleID: "errcheck", Severity: "error", FilePath: "core/x.go", Line: 10, Message: "unchecked error", Provenance: "bridge", Status: "new"},
	}
	setup := newFixture(core)

	_, err := setup.run(t)

	require.NoError(t, err)
	assert.Equal(t, []reportchecks.Finding{{
		Path: "core/x.go", Line: 10, Tool: "golangci-lint", RuleID: "errcheck", Severity: "error", Message: "unchecked error", Provenance: "bridge",
	}}, setup.publisher.published.Findings)
}

func TestNewCommand_RejectsInvalidInput(t *testing.T) {
	_, err := reportchecks.NewCommand("")
	require.ErrorIs(t, err, reportchecks.ErrInvalidCommand)

	_, err = reportchecks.NewCommand("/repo", reportchecks.WithPullRequest(-1))
	require.ErrorIs(t, err, reportchecks.ErrInvalidCommand)
}

func TestNewHandler_RejectsAMissingCollaborator(t *testing.T) {
	assert.Panics(t, func() { reportchecks.NewHandler(&fakeVerdicts{}, nil) })
	assert.Panics(t, func() { reportchecks.NewHandler(nil, &fakePublisher{}) })
}

func TestHandler_ProjectCarriesWhetherTheRunWasAbsoluteAndWhatDidNotRunInFull(t *testing.T) {
	verdict := passed("core", "abc123")
	verdict.Absolute = true
	verdict.Delta = &storedverdicts.Delta{HasPrevious: true, NewCount: 1}
	verdict.Findings = []storedverdicts.Finding{{Tool: "revive"}, {Tool: "revive"}}
	verdict.ToolFailures = []storedverdicts.ToolFailure{{Tool: "gosec", Reason: "timed out", Degraded: true}}
	verdict.AnalysisIncomplete = true
	setup := newFixture(verdict)

	_, err := setup.run(t)

	require.NoError(t, err)
	project := setup.publisher.published.Projects[0]
	assert.True(t, project.Absolute)
	assert.False(t, project.Compared)
	assert.Equal(t, []reportchecks.ToolFailure{{Tool: "gosec", Reason: "timed out", Degraded: true}}, project.Incomplete)
	assert.True(t, project.AnalysisIncomplete)
	assert.Equal(t, reportchecks.ConclusionSuccess, setup.publisher.published.Conclusion)
}

func TestHandler_AProjectThatWasNotJudgedIsReportedAsSuch(t *testing.T) {
	ghost := failed("ghost", "c1")
	ghost.Notes = []storedverdicts.Note{{Code: storedverdicts.NoteNotJudged, Text: "Project ghost was not judged: no target."}}
	setup := newFixture(passed("core", "c1"), ghost)

	_, err := setup.run(t)

	require.NoError(t, err)
	require.Len(t, setup.publisher.published.Projects, 2)
	assert.False(t, setup.publisher.published.Projects[0].NotJudged)
	assert.True(t, setup.publisher.published.Projects[1].NotJudged)
}

func TestHandler_AProjectWhoseFixedAreUnknownSaysWhy(t *testing.T) {
	verdict := passed("core", "c1")
	verdict.Compared = true
	verdict.Delta = &storedverdicts.Delta{HasPrevious: true, NewCount: 1, WhyFixedUnknown: "the analysis is incomplete"}
	setup := newFixture(verdict)

	_, err := setup.run(t)

	require.NoError(t, err)
	require.Len(t, setup.publisher.published.Projects, 1)
	assert.Equal(t, "the analysis is incomplete", setup.publisher.published.Projects[0].WhyFixedUnknown)
}

func TestHandler_WhetherTheRunWasComparedIsWhatTheStoredVerdictSaysNotWhatItsDeltaImplies(t *testing.T) {
	verdict := passed("core", "abc123")
	verdict.Delta = &storedverdicts.Delta{HasPrevious: true, NewCount: 1, FixedCount: 4}
	verdict.Findings = []storedverdicts.Finding{{Tool: "revive"}, {Tool: "revive"}}
	setup := newFixture(verdict)

	_, err := setup.run(t)

	require.NoError(t, err)
	project := setup.publisher.published.Projects[0]
	assert.False(t, project.Compared)
	assert.Equal(t, 2, project.New)
	assert.Zero(t, project.Fixed)
}

func TestHandler_ARunThatDidNotFinishStopsTheReportAndSaysWhichOneAndWhatToDo(t *testing.T) {
	cases := map[string]struct {
		unfinished []storedverdicts.Unfinished
		options    []reportchecks.CommandOption
		stopped    bool
	}{
		"a project, without --project":                     {unfinished: []storedverdicts.Unfinished{{Project: "core", StartedAt: morning}}, stopped: true},
		"the project of --project":                         {unfinished: []storedverdicts.Unfinished{{Project: "core"}}, options: []reportchecks.CommandOption{reportchecks.WithProject("core")}, stopped: true},
		"another project than the one of --project":        {unfinished: []storedverdicts.Unfinished{{Project: "web"}}, options: []reportchecks.CommandOption{reportchecks.WithProject("core")}},
		"a run of unknown projects, without --project":     {unfinished: []storedverdicts.Unfinished{{}}, stopped: true},
		"a full run of unknown projects with --project":    {unfinished: []storedverdicts.Unfinished{{Full: true}}, options: []reportchecks.CommandOption{reportchecks.WithProject("core")}, stopped: true},
		"a partial run of unknown projects with --project": {unfinished: []storedverdicts.Unfinished{{}}, options: []reportchecks.CommandOption{reportchecks.WithProject("core")}},
	}
	for name, given := range cases {
		t.Run(name, func(t *testing.T) {
			setup := newFixture(passed("core", "c1"), passed("web", "c1"))
			setup.verdicts.unfinished = given.unfinished

			_, err := setup.run(t, given.options...)

			if !given.stopped {
				require.NoError(t, err)
				assert.Equal(t, []string{"publish"}, setup.publisher.calls)
				return
			}
			var unfinished reportchecks.UnfinishedRunError
			require.ErrorAs(t, err, &unfinished)
			assert.Contains(t, err.Error(), "did not finish")
			assert.Contains(t, err.Error(), "run `gavel judge` again")
			assert.Empty(t, setup.publisher.calls)
		})
	}
}

func TestHandler_AReportThatCannotTellWhetherARunFinishedStops(t *testing.T) {
	setup := newFixture(passed("core", "c1"))
	setup.verdicts.markedErr = errors.New("permission denied")

	_, err := setup.run(t)

	require.ErrorContains(t, err, "permission denied")
	assert.Empty(t, setup.publisher.calls)
}

func withChanges(verdict storedverdicts.Verdict, files ...string) storedverdicts.Verdict {
	verdict.UncommittedChanges = files
	return verdict
}

func TestHandler_PublishesNothingWhenAVerdictWasJudgedWithChangesThatAreNotCommitted(t *testing.T) {
	setup := newFixture(withChanges(passed("core", "abc123"), "a.go", "dir/b.go"))

	_, err := setup.run(t, reportchecks.WithPullRequest(7))

	var refused reportchecks.UncommittedChangesError
	require.ErrorAs(t, err, &refused)
	assert.Empty(t, setup.publisher.calls, "neither the check nor the comment")
	assert.Equal(t, []string{"core"}, refused.Projects)
	assert.Equal(t, []string{"a.go", "dir/b.go"}, refused.Files)
	assert.Contains(t, err.Error(), "core")
	assert.Contains(t, err.Error(), "a.go, dir/b.go")
	assert.Contains(t, err.Error(), "commit")
	assert.Contains(t, err.Error(), "gavel judge")
}

func TestHandler_ACommitGivenByHandDoesNotPublishWhatWasJudgedWithChanges(t *testing.T) {
	setup := newFixture(withChanges(passed("core", "abc123"), "a.go"))

	_, err := setup.run(t, reportchecks.WithCommit("def456"))

	require.ErrorAs(t, err, new(reportchecks.UncommittedChangesError))
	assert.Empty(t, setup.publisher.calls)
}

func TestHandler_TheErrorNamesAtMostFiveFilesAndHowManyMore(t *testing.T) {
	setup := newFixture(withChanges(passed("core", "abc123"), "a", "b", "c", "d", "e", "f", "g"))

	_, err := setup.run(t)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "a, b, c, d, e and 2 more")
}

func TestHandler_TheErrorNamesEveryProjectThatHasThem(t *testing.T) {
	setup := newFixture(withChanges(passed("core", "abc123"), "a.go"), withChanges(passed("web", "abc123"), "a.go"), passed("api", "abc123"))

	_, err := setup.run(t)

	var refused reportchecks.UncommittedChangesError
	require.ErrorAs(t, err, &refused)
	assert.ElementsMatch(t, []string{"core", "web"}, refused.Projects)
	assert.Equal(t, []string{"a.go"}, refused.Files)
}

func TestHandler_AProjectJudgedCleanIsPublishedWhenTheOneThatIsAskedForHasNoChanges(t *testing.T) {
	setup := newFixture(withChanges(passed("core", "abc123"), "a.go"), passed("web", "abc123"))

	_, err := setup.run(t, reportchecks.WithProject("web"))

	require.NoError(t, err)
	assert.Equal(t, []string{"publish"}, setup.publisher.calls)
	_, err = setup.run(t, reportchecks.WithProject("core"))
	require.ErrorAs(t, err, new(reportchecks.UncommittedChangesError))
}

func TestHandler_AVerdictOfAnOlderRunWithChangesDoesNotStopTheReportOfTheNewestRun(t *testing.T) {
	older := withChanges(passed("core", "old111"), "a.go")
	older.StartedAt = morning.Add(-time.Hour)
	setup := newFixture(older, passed("web", "abc123"))

	_, err := setup.run(t)

	require.NoError(t, err)
	assert.Equal(t, "abc123", setup.publisher.published.HeadSHA)
}
