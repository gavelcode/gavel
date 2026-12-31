package casefiletest

import (
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	"github.com/usegavel/gavel/core/casefile/domain/repositories"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/circumstances"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/toolexecution"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type CaseFileSubject struct {
	Repository   repositories.CaseFileRepository
	TenantID     tenant.TenantID
	NewProjectID func() projectvo.ProjectID
}

var Epoch = time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

const (
	rerunDelay      = 24 * time.Hour
	minimumCoverage = 50
)

func OpenRun(tb testing.TB, subject CaseFileSubject, projectID projectvo.ProjectID, commit, branch string, startedAt time.Time) casefileagg.CaseFile {
	tb.Helper()
	commitSHA, err := casefilevo.NewCommitSHA(commit)
	require.NoError(tb, err)
	branchName := Branch(tb, branch)
	opened, err := casefileagg.NewCaseFile(subject.TenantID, projectID, commitSHA, branchName, startedAt, startedAt)
	require.NoError(tb, err)
	require.NoError(tb, subject.Repository.Save(tb.Context(), opened))
	return opened
}

func OpenAbsoluteRun(tb testing.TB, subject CaseFileSubject, projectID projectvo.ProjectID, commit, branch string, startedAt time.Time) casefileagg.CaseFile {
	tb.Helper()
	commitSHA, err := casefilevo.NewCommitSHA(commit)
	require.NoError(tb, err)
	opened, err := casefileagg.NewCaseFile(subject.TenantID, projectID, commitSHA, Branch(tb, branch), startedAt, startedAt, casefileagg.Absolute())
	require.NoError(tb, err)
	require.NoError(tb, subject.Repository.Save(tb.Context(), opened))
	return opened
}

func OpenRunSeenFirstAt(tb testing.TB, subject CaseFileSubject, projectID projectvo.ProjectID, commit, branch string, startedAt, seenAt time.Time) casefileagg.CaseFile {
	tb.Helper()
	commitSHA, err := casefilevo.NewCommitSHA(commit)
	require.NoError(tb, err)
	opened, err := casefileagg.NewCaseFile(subject.TenantID, projectID, commitSHA, Branch(tb, branch), startedAt, startedAt, casefileagg.CommitFirstSeenAt(seenAt))
	require.NoError(tb, err)
	require.NoError(tb, subject.Repository.Save(tb.Context(), opened))
	return opened
}

func CommitSeenAt(tb testing.TB, subject CaseFileSubject, projectID projectvo.ProjectID, commit, branch string) (time.Time, bool) {
	tb.Helper()
	commitSHA, err := casefilevo.NewCommitSHA(commit)
	require.NoError(tb, err)
	seen, known, err := subject.Repository.CommitSeenAt(tb.Context(), subject.TenantID, projectID, commitSHA, Branch(tb, branch))
	require.NoError(tb, err)
	return seen, known
}

func emptyGate(tb testing.TB) qualitygate.Gate {
	tb.Helper()
	gate, err := qualitygate.NewGate(nil)
	require.NoError(tb, err)
	return gate
}

func JudgeRun(tb testing.TB, subject CaseFileSubject, opened casefileagg.CaseFile) casefileagg.CaseFile {
	tb.Helper()
	stored := judgedInMemory(tb, subject, opened)
	require.NoError(tb, subject.Repository.Save(tb.Context(), stored))
	judged, err := subject.Repository.FindByID(tb.Context(), subject.TenantID, opened.ID())
	require.NoError(tb, err)
	return judged
}

func judgedInMemory(tb testing.TB, subject CaseFileSubject, opened casefileagg.CaseFile) casefileagg.CaseFile {
	tb.Helper()
	stored, err := subject.Repository.FindByID(tb.Context(), subject.TenantID, opened.ID())
	require.NoError(tb, err)
	gate, err := qualitygate.NewGate(nil)
	require.NoError(tb, err)
	if len(stored.Evidences()) == 0 {
		content, err := finding.NewContent(evidence.SubtypeCodeQuality, nil)
		require.NoError(tb, err)
		submitted, err := casefileagg.NewEvidence(evidence.SubtypeCodeQuality, Source(tb, "tool"), content, stored.StartedAt())
		require.NoError(tb, err)
		require.NoError(tb, stored.AddEvidence(submitted, stored.StartedAt()))
	}
	_, _, err = stored.Judge(gate, circumstances.New(), stored.StartedAt().Add(time.Minute))
	require.NoError(tb, err)
	return stored
}

func RunWithFindings(tb testing.TB, subject CaseFileSubject, projectID projectvo.ProjectID, commit string, fingerprints ...string) casefileagg.CaseFile {
	tb.Helper()
	opened := OpenRun(tb, subject, projectID, commit, "main", Epoch)
	stored, err := subject.Repository.FindByID(tb.Context(), subject.TenantID, opened.ID())
	require.NoError(tb, err)
	findings := make([]finding.Finding, 0, len(fingerprints))
	for _, fingerprint := range fingerprints {
		id, err := finding.NewFingerprintID(fingerprint)
		require.NoError(tb, err)
		found, err := finding.NewFinding("tool", "rule", finding.SeverityError, "file.go", 1, "message "+fingerprint, id)
		require.NoError(tb, err)
		findings = append(findings, found)
	}
	content, err := finding.NewContent(evidence.SubtypeCodeQuality, findings)
	require.NoError(tb, err)
	submitted, err := casefileagg.NewEvidence(evidence.SubtypeCodeQuality, Source(tb, "tool"), content, Epoch)
	require.NoError(tb, err)
	require.NoError(tb, stored.AddEvidence(submitted, Epoch))
	require.NoError(tb, subject.Repository.Save(tb.Context(), stored))
	saved, err := subject.Repository.FindByID(tb.Context(), subject.TenantID, opened.ID())
	require.NoError(tb, err)
	return saved
}

func JudgeAgainst(tb testing.TB, subject CaseFileSubject, run casefileagg.CaseFile, circumstance circumstances.Circumstances) casefileagg.CaseFile {
	tb.Helper()
	gate, err := qualitygate.NewGate(nil)
	require.NoError(tb, err)
	_, _, err = run.Judge(gate, circumstance, run.StartedAt().Add(time.Minute))
	require.NoError(tb, err)
	require.NoError(tb, subject.Repository.Save(tb.Context(), run))
	judged, err := subject.Repository.FindByID(tb.Context(), subject.TenantID, run.ID())
	require.NoError(tb, err)
	return judged
}

func Stored(tb testing.TB, subject CaseFileSubject, run casefileagg.CaseFile) bool {
	tb.Helper()
	_, err := subject.Repository.FindByID(tb.Context(), subject.TenantID, run.ID())
	if err == nil {
		return true
	}
	require.ErrorIs(tb, err, casefileagg.ErrCaseFileNotFound)
	return false
}

func VerifyCaseFileRepositoryContract(t *testing.T, newSubject func(t *testing.T) CaseFileSubject) {
	t.Helper()

	t.Run("a judged case file read back has the changes it was judged with", func(t *testing.T) {
		subject := newSubject(t)
		project := subject.NewProjectID()
		run := RunWithFindings(t, subject, project, "abc", "fp-new", "fp-kept")
		reference := Standing([]string{"fp-kept", "fp-gone"}, nil)

		judged := JudgeAgainst(t, subject, run, circumstances.New().ComparedWith(reference))

		found, compared := judged.Changes()
		require.True(t, compared)
		assert.Equal(t, []string{"fp-new"}, found.NewFingerprints())
		assert.Equal(t, 1, found.ExistingCount())
		assert.Equal(t, 1, found.ResolvedCount())
	})

	t.Run("a judged case file that found nothing new reads back with changes that say so", func(t *testing.T) {
		subject := newSubject(t)
		run := RunWithFindings(t, subject, subject.NewProjectID(), "abc", "fp-kept")

		judged := JudgeAgainst(t, subject, run, circumstances.New().ComparedWith(Standing([]string{"fp-kept"}, nil)))

		found, compared := judged.Changes()
		require.True(t, compared)
		assert.Zero(t, found.NewCount())
		assert.Equal(t, 1, found.ExistingCount())
	})

	t.Run("a case file judged without a comparison reads back without changes", func(t *testing.T) {
		subject := newSubject(t)
		run := RunWithFindings(t, subject, subject.NewProjectID(), "abc", "fp-1")

		judged := JudgeAgainst(t, subject, run, circumstances.New())

		_, compared := judged.Changes()
		assert.False(t, compared)
	})

	t.Run("a judged case file reads back the state of each of its rulings", func(t *testing.T) {
		subject := newSubject(t)
		run := RunWithFindings(t, subject, subject.NewProjectID(), "abc", "fp-1")
		failure, err := toolexecution.NewDegradedFailure("tool", "analysed part")
		require.NoError(t, err)
		degraded, err := toolexecution.NewContent([]toolexecution.Failure{failure})
		require.NoError(t, err)
		submitted, err := casefileagg.NewEvidence(evidence.SubtypeToolExecution, Source(t, "tool"), degraded, Epoch)
		require.NoError(t, err)
		require.NoError(t, run.AddEvidence(submitted, Epoch))
		strategy, err := qualitygate.NewCountBySeverity(0, 0, 0)
		require.NoError(t, err)
		quality, err := qualitygate.NewRule(evidence.SubtypeCodeQuality, strategy)
		require.NoError(t, err)
		percent, err := qualitygate.NewMinPercentage(minimumCoverage)
		require.NoError(t, err)
		coverage, err := qualitygate.NewRule(evidence.SubtypeCoverage, percent)
		require.NoError(t, err)
		gate, err := qualitygate.NewGate([]qualitygate.Rule{quality, coverage})
		require.NoError(t, err)
		_, _, err = run.Judge(gate, circumstances.New().WithoutTests(), run.StartedAt().Add(time.Minute))
		require.NoError(t, err)
		require.NoError(t, subject.Repository.Save(t.Context(), run))

		stored, err := subject.Repository.FindByID(t.Context(), subject.TenantID, run.ID())
		require.NoError(t, err)

		judged, _ := stored.Verdict()
		states := map[string]string{}
		for _, ruling := range judged.Rulings() {
			states[ruling.Subtype().String()] = ruling.State().String()
		}
		assert.Equal(t, map[string]string{"code_quality": "failed", "coverage": "not_evaluated", "tests": "not_evaluated", "tool_execution": "failed"}, states)
	})

	t.Run("a judged case file reads back what may become the baseline", func(t *testing.T) {
		subject := newSubject(t)
		run := RunWithFindings(t, subject, subject.NewProjectID(), "abc", "fp-1")
		_, _, err := run.Judge(emptyGate(t), circumstances.New().OverPartOfTheProject().WithoutCoverage(casefilevo.CoverageNoData), run.StartedAt().Add(time.Minute))
		require.NoError(t, err)
		require.NoError(t, subject.Repository.Save(t.Context(), run))

		stored, err := subject.Repository.FindByID(t.Context(), subject.TenantID, run.ID())
		require.NoError(t, err)

		assert.False(t, stored.WhatWasSeenMayBecomeTheBaseline())
		assert.False(t, stored.CoverageMayBecomeTheBaseline())
	})

	t.Run("a judged case file of the whole project reads back as giving everything to the baseline", func(t *testing.T) {
		subject := newSubject(t)
		run := RunWithFindings(t, subject, subject.NewProjectID(), "abc", "fp-1")
		_, _, err := run.Judge(emptyGate(t), circumstances.New().WithTests(casefilevo.TestsPassed), run.StartedAt().Add(time.Minute))
		require.NoError(t, err)
		require.NoError(t, subject.Repository.Save(t.Context(), run))

		stored, err := subject.Repository.FindByID(t.Context(), subject.TenantID, run.ID())
		require.NoError(t, err)

		assert.True(t, stored.WhatWasSeenMayBecomeTheBaseline())
		assert.True(t, stored.CoverageMayBecomeTheBaseline())
	})

	t.Run("a judged case file reads back what it did not look at", func(t *testing.T) {
		subject := newSubject(t)
		run := RunWithFindings(t, subject, subject.NewProjectID(), "abc", "fp-1")
		left := []standing.Origin{standing.NewOrigin(Source(t, "clippy"), "backend/left.rs"), standing.NewOrigin(Source(t, "archtest (go)"), "arch/left")}
		_, _, err := run.Judge(emptyGate(t), circumstances.New().NotLookingAt(left), run.StartedAt().Add(time.Minute))
		require.NoError(t, err)
		require.NoError(t, subject.Repository.Save(t.Context(), run))

		stored, err := subject.Repository.FindByID(t.Context(), subject.TenantID, run.ID())
		require.NoError(t, err)

		assert.ElementsMatch(t, left, stored.NotLookedAt())
	})

	t.Run("a judged case file that did not say what it did not look at reads back looking at everything", func(t *testing.T) {
		subject := newSubject(t)
		run := RunWithFindings(t, subject, subject.NewProjectID(), "abc", "fp-1")
		_, _, err := run.Judge(emptyGate(t), circumstances.New(), run.StartedAt().Add(time.Minute))
		require.NoError(t, err)
		require.NoError(t, subject.Repository.Save(t.Context(), run))

		stored, err := subject.Repository.FindByID(t.Context(), subject.TenantID, run.ID())
		require.NoError(t, err)

		assert.Empty(t, stored.NotLookedAt())
	})

	t.Run("a case file reads back the scope it looked at", func(t *testing.T) {
		subject := newSubject(t)
		pattern, err := projectvo.NewTargetPattern("//backend/...")
		require.NoError(t, err)
		exclude, err := projectvo.NewTargetPattern("//backend/legacy/...")
		require.NoError(t, err)
		scope, err := projectvo.NewScope(pattern, []projectvo.TargetPattern{exclude})
		require.NoError(t, err)
		commitSHA, err := casefilevo.NewCommitSHA("abc")
		require.NoError(t, err)
		opened, err := casefileagg.NewCaseFile(subject.TenantID, subject.NewProjectID(), commitSHA, Branch(t, "main"), Epoch, Epoch, casefileagg.LookingAt(scope))
		require.NoError(t, err)
		require.NoError(t, subject.Repository.Save(t.Context(), opened))

		stored, err := subject.Repository.FindByID(t.Context(), subject.TenantID, opened.ID())
		require.NoError(t, err)

		read, looked := stored.Scope()
		require.True(t, looked)
		assert.Equal(t, "//backend/...", read.Pattern().String())
		require.Len(t, read.Excludes(), 1)
		assert.Equal(t, "//backend/legacy/...", read.Excludes()[0].String())
	})

	t.Run("a case file that never said its scope reads back without one", func(t *testing.T) {
		subject := newSubject(t)
		run := OpenRun(t, subject, subject.NewProjectID(), "abc", "main", Epoch)

		stored, err := subject.Repository.FindByID(t.Context(), subject.TenantID, run.ID())
		require.NoError(t, err)

		_, looked := stored.Scope()
		assert.False(t, looked)
	})

	t.Run("saving the same case file again keeps one copy of each evidence it holds", func(t *testing.T) {
		subject := newSubject(t)
		run := RunWithFindings(t, subject, subject.NewProjectID(), "abc", "fp-1", "fp-2")

		loaded, err := subject.Repository.FindByID(t.Context(), subject.TenantID, run.ID())
		require.NoError(t, err)
		require.NoError(t, subject.Repository.Save(t.Context(), loaded))

		again, err := subject.Repository.FindByID(t.Context(), subject.TenantID, run.ID())
		require.NoError(t, err)
		require.Len(t, again.Evidences(), 1)
		assert.True(t, run.Evidences()[0].ID().Equal(again.Evidences()[0].ID()))
	})

	t.Run("an open case file has no changes", func(t *testing.T) {
		subject := newSubject(t)
		run := RunWithFindings(t, subject, subject.NewProjectID(), "abc", "fp-1")

		_, compared := run.Changes()

		assert.False(t, compared)
	})

	t.Run("several runs of one commit can be open at the same time", func(t *testing.T) {
		subject := newSubject(t)
		project := subject.NewProjectID()

		first := OpenRun(t, subject, project, "abc", "main", Epoch)
		second := OpenRun(t, subject, project, "abc", "main", Epoch.Add(time.Second))

		assert.True(t, Stored(t, subject, first))
		assert.True(t, Stored(t, subject, second))
	})

	t.Run("opening a run removes no other run", func(t *testing.T) {
		subject := newSubject(t)
		project := subject.NewProjectID()
		earlier := JudgeRun(t, subject, OpenRun(t, subject, project, "abc", "main", Epoch))

		OpenRun(t, subject, project, "abc", "main", Epoch.Add(time.Hour))

		assert.True(t, Stored(t, subject, earlier))
	})

	t.Run("a judged run replaces the earlier judged runs of its project, commit and branch", func(t *testing.T) {
		subject := newSubject(t)
		project := subject.NewProjectID()
		earlier := JudgeRun(t, subject, OpenRun(t, subject, project, "abc", "main", Epoch))
		later := JudgeRun(t, subject, OpenRun(t, subject, project, "abc", "main", Epoch.Add(time.Hour)))

		require.NoError(t, subject.Repository.ReplaceEarlierRuns(t.Context(), later))

		assert.False(t, Stored(t, subject, earlier))
		assert.True(t, Stored(t, subject, later))
	})

	t.Run("an absolute run does not replace the normal run of its commit", func(t *testing.T) {
		subject := newSubject(t)
		project := subject.NewProjectID()
		normal := JudgeRun(t, subject, OpenRun(t, subject, project, "abc", "main", Epoch))
		absolute := JudgeRun(t, subject, OpenAbsoluteRun(t, subject, project, "abc", "main", Epoch.Add(time.Hour)))

		require.NoError(t, subject.Repository.ReplaceEarlierRuns(t.Context(), absolute))

		assert.True(t, Stored(t, subject, normal))
		assert.True(t, Stored(t, subject, absolute))
	})

	t.Run("a normal run does not replace the absolute run of its commit", func(t *testing.T) {
		subject := newSubject(t)
		project := subject.NewProjectID()
		absolute := JudgeRun(t, subject, OpenAbsoluteRun(t, subject, project, "abc", "main", Epoch))
		normal := JudgeRun(t, subject, OpenRun(t, subject, project, "abc", "main", Epoch.Add(time.Hour)))

		require.NoError(t, subject.Repository.ReplaceEarlierRuns(t.Context(), normal))

		assert.True(t, Stored(t, subject, absolute))
		assert.True(t, Stored(t, subject, normal))
	})

	t.Run("an absolute run replaces the earlier absolute runs of its commit", func(t *testing.T) {
		subject := newSubject(t)
		project := subject.NewProjectID()
		earlier := JudgeRun(t, subject, OpenAbsoluteRun(t, subject, project, "abc", "main", Epoch))
		later := JudgeRun(t, subject, OpenAbsoluteRun(t, subject, project, "abc", "main", Epoch.Add(time.Hour)))

		require.NoError(t, subject.Repository.ReplaceEarlierRuns(t.Context(), later))

		assert.False(t, Stored(t, subject, earlier))
		assert.True(t, Stored(t, subject, later))
	})

	t.Run("a judged run never replaces a run that is not judged", func(t *testing.T) {
		subject := newSubject(t)
		project := subject.NewProjectID()
		working := OpenRun(t, subject, project, "abc", "main", Epoch)
		judged := JudgeRun(t, subject, OpenRun(t, subject, project, "abc", "main", Epoch.Add(time.Hour)))

		require.NoError(t, subject.Repository.ReplaceEarlierRuns(t.Context(), judged))

		assert.True(t, Stored(t, subject, working))
		assert.True(t, Stored(t, subject, judged))
	})

	t.Run("a judged run whose stored run is not judged replaces nothing", func(t *testing.T) {
		subject := newSubject(t)
		project := subject.NewProjectID()
		earlier := JudgeRun(t, subject, OpenRun(t, subject, project, "abc", "main", Epoch))
		working := OpenRun(t, subject, project, "abc", "main", Epoch.Add(time.Hour))
		judgedButNotSaved := judgedInMemory(t, subject, working)

		err := subject.Repository.ReplaceEarlierRuns(t.Context(), judgedButNotSaved)

		require.ErrorIs(t, err, casefileagg.ErrCaseFileNotFound)
		assert.True(t, Stored(t, subject, earlier))
		assert.True(t, Stored(t, subject, working))
	})

	t.Run("a run that is not judged replaces nothing", func(t *testing.T) {
		subject := newSubject(t)
		project := subject.NewProjectID()
		earlier := JudgeRun(t, subject, OpenRun(t, subject, project, "abc", "main", Epoch))
		working := OpenRun(t, subject, project, "abc", "main", Epoch.Add(time.Hour))

		err := subject.Repository.ReplaceEarlierRuns(t.Context(), working)

		require.ErrorIs(t, err, casefileagg.ErrNotJudged)
		assert.True(t, Stored(t, subject, earlier))
		assert.True(t, Stored(t, subject, working))
	})

	for _, order := range []string{"the later run is judged first", "the earlier run is judged first"} {
		t.Run("the run that started last stays whichever is judged last: "+order, func(t *testing.T) {
			subject := newSubject(t)
			project := subject.NewProjectID()
			earlier := OpenRun(t, subject, project, "abc", "main", Epoch)
			later := OpenRun(t, subject, project, "abc", "main", Epoch.Add(time.Hour))
			judgedInOrder := []casefileagg.CaseFile{later, earlier}
			if order == "the earlier run is judged first" {
				judgedInOrder = []casefileagg.CaseFile{earlier, later}
			}

			for _, opened := range judgedInOrder {
				judged := JudgeRun(t, subject, opened)
				err := subject.Repository.ReplaceEarlierRuns(t.Context(), judged)
				require.NoError(t, err)
			}

			assert.False(t, Stored(t, subject, earlier))
			assert.True(t, Stored(t, subject, later))
		})
	}

	t.Run("a judged run that is replaced by a later one is not an error for the one that goes", func(t *testing.T) {
		subject := newSubject(t)
		project := subject.NewProjectID()
		later := JudgeRun(t, subject, OpenRun(t, subject, project, "abc", "main", Epoch.Add(time.Hour)))
		earlier := JudgeRun(t, subject, OpenRun(t, subject, project, "abc", "main", Epoch))

		require.NoError(t, subject.Repository.ReplaceEarlierRuns(t.Context(), earlier))
		require.NoError(t, subject.Repository.ReplaceEarlierRuns(t.Context(), later))

		assert.False(t, Stored(t, subject, earlier))
		assert.True(t, Stored(t, subject, later))
	})

	t.Run("runs judged at the same moment leave the one that started last", func(t *testing.T) {
		subject := newSubject(t)
		project := subject.NewProjectID()
		opened := make([]casefileagg.CaseFile, 0, 8)
		for offset := range 8 {
			opened = append(opened, JudgeRun(t, subject, OpenRun(t, subject, project, "abc", "main", Epoch.Add(time.Duration(offset)*time.Minute))))
		}

		var group sync.WaitGroup
		for _, run := range opened {
			group.Add(1)
			go func() {
				defer group.Done()
				err := subject.Repository.ReplaceEarlierRuns(t.Context(), run)
				if err != nil {
					assert.ErrorIs(t, err, casefileagg.ErrCaseFileNotFound)
				}
			}()
		}
		group.Wait()

		for position, run := range opened {
			assert.Equal(t, position == len(opened)-1, Stored(t, subject, run), "run %d", position)
		}
	})

	t.Run("two judged runs that started together do not replace each other", func(t *testing.T) {
		subject := newSubject(t)
		project := subject.NewProjectID()
		first := JudgeRun(t, subject, OpenRun(t, subject, project, "abc", "main", Epoch))
		second := JudgeRun(t, subject, OpenRun(t, subject, project, "abc", "main", Epoch))

		for _, run := range []casefileagg.CaseFile{first, second} {
			err := subject.Repository.ReplaceEarlierRuns(t.Context(), run)
			if err != nil {
				require.ErrorIs(t, err, casefileagg.ErrCaseFileNotFound)
			}
		}

		survivors := 0
		for _, run := range []casefileagg.CaseFile{first, second} {
			if Stored(t, subject, run) {
				survivors++
			}
		}
		assert.Equal(t, 1, survivors)
	})

	t.Run("a run that was replaced is not found", func(t *testing.T) {
		subject := newSubject(t)
		project := subject.NewProjectID()
		earlier := JudgeRun(t, subject, OpenRun(t, subject, project, "abc", "main", Epoch))
		later := JudgeRun(t, subject, OpenRun(t, subject, project, "abc", "main", Epoch.Add(time.Hour)))
		require.NoError(t, subject.Repository.ReplaceEarlierRuns(t.Context(), later))

		err := subject.Repository.ReplaceEarlierRuns(t.Context(), earlier)

		require.ErrorIs(t, err, casefileagg.ErrCaseFileNotFound)
	})

	t.Run("runs of another commit, branch or project are kept", func(t *testing.T) {
		subject := newSubject(t)
		project := subject.NewProjectID()
		otherCommit := JudgeRun(t, subject, OpenRun(t, subject, project, "def", "main", Epoch))
		otherBranch := JudgeRun(t, subject, OpenRun(t, subject, project, "abc", "feature", Epoch))
		otherProject := JudgeRun(t, subject, OpenRun(t, subject, subject.NewProjectID(), "abc", "main", Epoch))
		later := JudgeRun(t, subject, OpenRun(t, subject, project, "abc", "main", Epoch.Add(time.Hour)))

		require.NoError(t, subject.Repository.ReplaceEarlierRuns(t.Context(), later))

		assert.True(t, Stored(t, subject, otherCommit))
		assert.True(t, Stored(t, subject, otherBranch))
		assert.True(t, Stored(t, subject, otherProject))
	})

	t.Run("a commit nobody ran has no moment it was first seen", func(t *testing.T) {
		subject := newSubject(t)

		_, known := CommitSeenAt(t, subject, subject.NewProjectID(), "abc", "main")

		assert.False(t, known)
	})

	t.Run("the first run of a commit saw it when it started, judged or not", func(t *testing.T) {
		subject := newSubject(t)
		project := subject.NewProjectID()
		OpenRun(t, subject, project, "abc", "main", Epoch)

		seen, known := CommitSeenAt(t, subject, project, "abc", "main")

		require.True(t, known)
		assert.True(t, Epoch.Equal(seen), "seen %s", seen)
	})

	t.Run("the commit was seen when the earliest of its runs started", func(t *testing.T) {
		subject := newSubject(t)
		project := subject.NewProjectID()
		OpenRun(t, subject, project, "abc", "main", Epoch.Add(time.Hour))
		OpenRun(t, subject, project, "abc", "main", Epoch)
		OpenRun(t, subject, project, "abc", "main", Epoch.Add(2*time.Hour))

		seen, known := CommitSeenAt(t, subject, project, "abc", "main")

		require.True(t, known)
		assert.True(t, Epoch.Equal(seen), "seen %s", seen)
	})

	t.Run("the run that stays takes the earliest moment its commit was seen", func(t *testing.T) {
		subject := newSubject(t)
		project := subject.NewProjectID()
		earlier := JudgeRun(t, subject, OpenRun(t, subject, project, "abc", "main", Epoch))
		later := JudgeRun(t, subject, OpenRun(t, subject, project, "abc", "main", Epoch.Add(time.Hour)))

		require.NoError(t, subject.Repository.ReplaceEarlierRuns(t.Context(), later))

		assert.False(t, Stored(t, subject, earlier))
		kept, err := subject.Repository.FindByID(t.Context(), subject.TenantID, later.ID())
		require.NoError(t, err)
		assert.True(t, Epoch.Equal(kept.CommitSeenAt()), "kept run says %s", kept.CommitSeenAt())
		seen, known := CommitSeenAt(t, subject, project, "abc", "main")
		require.True(t, known)
		assert.True(t, Epoch.Equal(seen), "seen %s", seen)
	})

	t.Run("the run that stays takes the moment the commit was seen by a run that was never judged", func(t *testing.T) {
		subject := newSubject(t)
		project := subject.NewProjectID()
		OpenRun(t, subject, project, "abc", "main", Epoch)
		later := JudgeRun(t, subject, OpenRun(t, subject, project, "abc", "main", Epoch.Add(time.Hour)))

		require.NoError(t, subject.Repository.ReplaceEarlierRuns(t.Context(), later))

		kept, err := subject.Repository.FindByID(t.Context(), subject.TenantID, later.ID())
		require.NoError(t, err)
		assert.True(t, Epoch.Equal(kept.CommitSeenAt()), "kept run says %s", kept.CommitSeenAt())
	})

	t.Run("a run of a commit seen before keeps the moment it was first seen", func(t *testing.T) {
		subject := newSubject(t)
		project := subject.NewProjectID()
		again := OpenRunSeenFirstAt(t, subject, project, "abc", "main", Epoch.Add(rerunDelay), Epoch)

		stored, err := subject.Repository.FindByID(t.Context(), subject.TenantID, again.ID())
		require.NoError(t, err)

		assert.True(t, Epoch.Equal(stored.CommitSeenAt()), "seen %s", stored.CommitSeenAt())
		assert.True(t, Epoch.Add(rerunDelay).Equal(stored.StartedAt()), "started %s", stored.StartedAt())
	})

	t.Run("the moment survives the replacement of the first run by a run of the same commit", func(t *testing.T) {
		subject := newSubject(t)
		project := subject.NewProjectID()
		first := JudgeRun(t, subject, OpenRun(t, subject, project, "abc", "main", Epoch))
		again := JudgeRun(t, subject, OpenRunSeenFirstAt(t, subject, project, "abc", "main", Epoch.Add(rerunDelay), Epoch))

		require.NoError(t, subject.Repository.ReplaceEarlierRuns(t.Context(), again))

		assert.False(t, Stored(t, subject, first))
		seen, known := CommitSeenAt(t, subject, project, "abc", "main")
		require.True(t, known)
		assert.True(t, Epoch.Equal(seen), "seen %s", seen)
	})

	t.Run("a commit is seen per branch, project and tenant", func(t *testing.T) {
		subject := newSubject(t)
		project := subject.NewProjectID()
		OpenRun(t, subject, project, "abc", "main", Epoch)

		_, otherBranch := CommitSeenAt(t, subject, project, "abc", "feature")
		_, otherProject := CommitSeenAt(t, subject, subject.NewProjectID(), "abc", "main")
		_, otherCommit := CommitSeenAt(t, subject, project, "def", "main")
		commitSHA, err := casefilevo.NewCommitSHA("abc")
		require.NoError(t, err)
		_, otherTenant, err := subject.Repository.CommitSeenAt(t.Context(), tenant.NewTenantID(uuid.New()), project, commitSHA, Branch(t, "main"))
		require.NoError(t, err)

		assert.False(t, otherBranch)
		assert.False(t, otherProject)
		assert.False(t, otherCommit)
		assert.False(t, otherTenant)
	})

	t.Run("a run that never finished and was opened before the moment is deleted", func(t *testing.T) {
		subject := newSubject(t)
		project := subject.NewProjectID()
		abandoned := RunWithFindings(t, subject, project, "abc", "fp-1")

		require.NoError(t, subject.Repository.DeleteAbandonedRuns(t.Context(), subject.TenantID, project, AbandonedUntil(t, time.Now().Add(time.Hour))))

		assert.False(t, Stored(t, subject, abandoned))
	})

	t.Run("a run that never finished and was opened after the moment is kept", func(t *testing.T) {
		subject := newSubject(t)
		project := subject.NewProjectID()
		recent := OpenRun(t, subject, project, "abc", "main", Epoch)

		require.NoError(t, subject.Repository.DeleteAbandonedRuns(t.Context(), subject.TenantID, project, AbandonedUntil(t, time.Now().Add(-time.Hour))))

		assert.True(t, Stored(t, subject, recent))
	})

	t.Run("a judged run is kept whatever its age", func(t *testing.T) {
		subject := newSubject(t)
		project := subject.NewProjectID()
		judged := JudgeRun(t, subject, OpenRun(t, subject, project, "abc", "main", Epoch))

		require.NoError(t, subject.Repository.DeleteAbandonedRuns(t.Context(), subject.TenantID, project, AbandonedUntil(t, time.Now().Add(casefilevo.AbandonedAfter))))

		assert.True(t, Stored(t, subject, judged))
	})

	t.Run("deleting the abandoned runs of a project leaves the runs of other projects", func(t *testing.T) {
		subject := newSubject(t)
		project := subject.NewProjectID()
		other := OpenRun(t, subject, subject.NewProjectID(), "abc", "main", Epoch)
		abandoned := OpenRun(t, subject, project, "abc", "main", Epoch)

		require.NoError(t, subject.Repository.DeleteAbandonedRuns(t.Context(), subject.TenantID, project, AbandonedUntil(t, time.Now().Add(time.Hour))))

		assert.False(t, Stored(t, subject, abandoned))
		assert.True(t, Stored(t, subject, other))
	})

	t.Run("deleting the abandoned runs for another tenant leaves the runs of this one", func(t *testing.T) {
		subject := newSubject(t)
		project := subject.NewProjectID()
		run := OpenRun(t, subject, project, "abc", "main", Epoch)

		require.NoError(t, subject.Repository.DeleteAbandonedRuns(t.Context(), tenant.NewTenantID(uuid.New()), project, AbandonedUntil(t, time.Now().Add(time.Hour))))

		assert.True(t, Stored(t, subject, run))
	})

	t.Run("deleting the abandoned runs of a project without any is not an error", func(t *testing.T) {
		subject := newSubject(t)

		err := subject.Repository.DeleteAbandonedRuns(t.Context(), subject.TenantID, subject.NewProjectID(), AbandonedUntil(t, time.Now().Add(time.Hour)))

		require.NoError(t, err)
	})
}
