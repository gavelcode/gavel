package casefiletest

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	"github.com/usegavel/gavel/core/casefile/domain/repositories"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/circumstances"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type CaseFileSubject struct {
	Repository   repositories.CaseFileRepository
	TenantID     tenant.TenantID
	NewProjectID func() projectvo.ProjectID
}

var Epoch = time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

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

func JudgeRun(tb testing.TB, subject CaseFileSubject, opened casefileagg.CaseFile) casefileagg.CaseFile {
	tb.Helper()
	stored, err := subject.Repository.FindByID(tb.Context(), subject.TenantID, opened.ID())
	require.NoError(tb, err)
	gate, err := qualitygate.NewGate(nil)
	require.NoError(tb, err)
	_, err = stored.Judge(gate, circumstances.New(), stored.StartedAt().Add(time.Minute))
	require.NoError(tb, err)
	require.NoError(tb, subject.Repository.Save(tb.Context(), stored))
	judged, err := subject.Repository.FindByID(tb.Context(), subject.TenantID, opened.ID())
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

	t.Run("a judged run never replaces a run that is not judged", func(t *testing.T) {
		subject := newSubject(t)
		project := subject.NewProjectID()
		working := OpenRun(t, subject, project, "abc", "main", Epoch)
		judged := JudgeRun(t, subject, OpenRun(t, subject, project, "abc", "main", Epoch.Add(time.Hour)))

		require.NoError(t, subject.Repository.ReplaceEarlierRuns(t.Context(), judged))

		assert.True(t, Stored(t, subject, working))
		assert.True(t, Stored(t, subject, judged))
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

	t.Run("a judged run is never replaced by an earlier one", func(t *testing.T) {
		subject := newSubject(t)
		project := subject.NewProjectID()
		later := JudgeRun(t, subject, OpenRun(t, subject, project, "abc", "main", Epoch.Add(time.Hour)))
		earlier := JudgeRun(t, subject, OpenRun(t, subject, project, "abc", "main", Epoch))

		require.NoError(t, subject.Repository.ReplaceEarlierRuns(t.Context(), earlier))

		assert.True(t, Stored(t, subject, later))
		assert.True(t, Stored(t, subject, earlier))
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
}
