package file_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/pleading/application/file"
	pleadingagg "github.com/usegavel/gavel/core/pleading/domain/aggregates"
	pleadingvo "github.com/usegavel/gavel/core/pleading/domain/valueobjects"
	"github.com/usegavel/gavel/core/pleading/pleadingtest"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type fixture struct {
	repository *pleadingtest.Repository
	runs       *fakeRuns
	handler    *file.Handler
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	repository := pleadingtest.NewRepository()
	runs := &fakeRuns{run: pleadingtest.Run(t, "abc123", "feature", pleadingtest.Moment), judged: true}
	return fixture{repository: repository, runs: runs, handler: file.NewHandler(repository, runs, &fakeProjects{})}
}

func commandWith(t *testing.T, number int, title, commit string) file.Command {
	t.Helper()
	cmd, err := file.NewCommand(pleadingtest.Tenant.String(), projectText, number, title, "alice", "feature", "main", commit, "feature")
	require.NoError(t, err)
	return cmd
}

func (f fixture) stored(t *testing.T, cmd file.Command) pleadingagg.Pleading {
	t.Helper()
	found, err := f.repository.FindByNumber(t.Context(), cmd.TenantID(), cmd.ProjectID(), cmd.Number())
	require.NoError(t, err)
	return found
}

func TestNewHandlerPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { file.NewHandler(nil, &fakeRuns{}, &fakeProjects{}) })
	assert.Panics(t, func() { file.NewHandler(pleadingtest.NewRepository(), nil, &fakeProjects{}) })
	assert.Panics(t, func() { file.NewHandler(pleadingtest.NewRepository(), &fakeRuns{}, nil) })
}

func TestExecuteFilesAPleadingAndAnswersTheIdThatIsStored(t *testing.T) {
	fix := newFixture(t)
	cmd := commandWith(t, 42, "Add login", "abc123")

	result, err := fix.handler.Execute(t.Context(), cmd)

	require.NoError(t, err)
	assert.True(t, result.Created)
	stored := fix.stored(t, cmd)
	assert.Equal(t, stored.ID().String(), result.PleadingID)
	assert.Equal(t, "Add login", stored.Proposal().Title().String())
	assert.Equal(t, "abc123", stored.Run().Commit().String())
	require.Len(t, result.Events, 1)
	assert.Equal(t, pleadingagg.EventNameFiled, result.Events[0].Name)
	assert.Equal(t, []string{"abc123@feature"}, fix.runs.asked)
}

func TestExecuteFilingTheSameNumberAgainAmendsItAndKeepsItsId(t *testing.T) {
	fix := newFixture(t)
	first, err := fix.handler.Execute(t.Context(), commandWith(t, 42, "Add login", "abc123"))
	require.NoError(t, err)
	fix.runs.run = pleadingtest.Run(t, "def456", "feature", pleadingtest.Moment.Add(time.Minute))

	again := commandWith(t, 42, "Add login and logout", "def456")
	second, err := fix.handler.Execute(t.Context(), again)

	require.NoError(t, err)
	assert.False(t, second.Created)
	assert.Equal(t, first.PleadingID, second.PleadingID)
	stored := fix.stored(t, again)
	assert.Equal(t, first.PleadingID, stored.ID().String())
	assert.Equal(t, "Add login and logout", stored.Proposal().Title().String())
	assert.Equal(t, "def456", stored.Run().Commit().String())
	assert.Equal(t, 2, stored.Version())
	require.Len(t, second.Events, 1)
	assert.Equal(t, pleadingagg.EventNameAmended, second.Events[0].Name)
}

func TestExecuteFilingWhatIsAlreadyThereChangesNothingAndAnswersTheStoredId(t *testing.T) {
	fix := newFixture(t)
	cmd := commandWith(t, 42, "Add login", "abc123")
	first, err := fix.handler.Execute(t.Context(), cmd)
	require.NoError(t, err)
	attempts := fix.repository.SaveAttempts()

	second, err := fix.handler.Execute(t.Context(), cmd)

	require.NoError(t, err)
	assert.False(t, second.Created)
	assert.Equal(t, first.PleadingID, second.PleadingID)
	assert.Empty(t, second.Events)
	assert.Equal(t, attempts, fix.repository.SaveAttempts(), "nothing was saved")
}

func TestExecuteWithARunThatStartedBeforeTheOneItStandsOnChangesNothing(t *testing.T) {
	fix := newFixture(t)
	_, err := fix.handler.Execute(t.Context(), commandWith(t, 42, "Add login", "abc123"))
	require.NoError(t, err)
	fix.runs.run = pleadingtest.Run(t, "slow", "feature", pleadingtest.Moment.Add(-time.Hour))
	slow := commandWith(t, 42, "Stale title", "slow")

	result, err := fix.handler.Execute(t.Context(), slow)

	require.NoError(t, err)
	assert.False(t, result.Created)
	stored := fix.stored(t, slow)
	assert.Equal(t, "Add login", stored.Proposal().Title().String())
	assert.Equal(t, "abc123", stored.Run().Commit().String())
}

func TestExecuteWithoutAJudgedRunRefusesWithAConflictThatSaysWhatToDo(t *testing.T) {
	fix := newFixture(t)
	fix.runs.judged = false
	cmd := commandWith(t, 42, "Add login", "abc123")

	_, err := fix.handler.Execute(t.Context(), cmd)

	require.Error(t, err)
	require.ErrorIs(t, err, file.ErrNoJudgedRun)
	assert.Equal(t, failure.Conflict, failure.Of(err))
	assert.Contains(t, err.Error(), "no judged run of commit abc123 on branch feature: ")
	assert.Contains(t, err.Error(), "gavel judge")
	assert.Contains(t, err.Error(), "--absolute")
	assert.NotContains(t, err.Error(), "baseline")
	assert.Zero(t, fix.repository.SaveAttempts())
	_, findErr := fix.repository.FindByNumber(t.Context(), cmd.TenantID(), cmd.ProjectID(), cmd.Number())
	require.ErrorIs(t, findErr, pleadingagg.ErrPleadingNotFound)
}

func TestExecuteSaysWhenTheRunsCannotBeAsked(t *testing.T) {
	fix := newFixture(t)
	cause := errors.New("casefile store is down")
	fix.runs.err = cause

	_, err := fix.handler.Execute(t.Context(), commandWith(t, 1, "t", "abc123"))

	require.ErrorIs(t, err, cause)
	assert.Contains(t, err.Error(), "find the judged run of commit abc123 on branch feature")
	assert.Zero(t, failure.Of(err))
}

func TestExecuteSaysWhenThePleadingCannotBeLoadedOrSaved(t *testing.T) {
	fix := newFixture(t)
	cause := errors.New("pleading store is down")
	fix.repository.FindErr = cause
	_, err := fix.handler.Execute(t.Context(), commandWith(t, 1, "t", "abc123"))
	require.ErrorIs(t, err, cause)
	assert.Contains(t, err.Error(), "load pleading 1")

	fix.repository.FindErr = nil
	fix.repository.SaveErr = cause
	_, err = fix.handler.Execute(t.Context(), commandWith(t, 1, "t", "abc123"))
	require.ErrorIs(t, err, cause)
	assert.Contains(t, err.Error(), "save pleading 1")
	assert.Equal(t, 1, fix.repository.SaveAttempts(), "a store that is down is not retried")
}

func TestExecuteRetriesWhenSomebodyElseChangedItFirst(t *testing.T) {
	fix := newFixture(t)
	cmd := commandWith(t, 42, "Add login", "abc123")
	_, err := fix.handler.Execute(t.Context(), cmd)
	require.NoError(t, err)
	fix.runs.run = pleadingtest.Run(t, "def456", "feature", pleadingtest.Moment.Add(time.Minute))
	fix.repository.ConflictOnNextSaves(3)

	result, err := fix.handler.Execute(t.Context(), commandWith(t, 42, "Add login", "def456"))

	require.NoError(t, err)
	assert.False(t, result.Created)
	assert.Equal(t, "def456", fix.stored(t, cmd).Run().Commit().String())
	assert.Equal(t, 5, fix.repository.SaveAttempts())
}

func TestExecuteGivesUpAfterTheAttemptsWhenItNeverStopsConflicting(t *testing.T) {
	fix := newFixture(t)
	fix.repository.ConflictOnNextSaves(file.MaxAttempts + 5)

	_, err := fix.handler.Execute(t.Context(), commandWith(t, 42, "Add login", "abc123"))

	require.ErrorIs(t, err, pleadingagg.ErrConcurrentUpdate)
	assert.Contains(t, err.Error(), "save pleading 42")
	assert.Equal(t, file.MaxAttempts, fix.repository.SaveAttempts())
}

func TestExecuteWhenAnotherFiledTheSameNumberFirstAmendsInsteadOfFailing(t *testing.T) {
	fix := newFixture(t)
	cmd := commandWith(t, 42, "Mine", "abc123")
	fix.repository.BeforeNextSave(func() {
		other, err := pleadingagg.FilePleading(cmd.TenantID(), cmd.ProjectID(), cmd.Number(),
			pleadingtest.Proposal(t, "Theirs", "bob", "feature", "main"), pleadingtest.Run(t, "abc123", "feature", pleadingtest.Moment.Add(-time.Minute)), pleadingtest.Moment)
		require.NoError(t, err)
		require.NoError(t, fix.repository.PleadingRepository.Save(context.Background(), other))
	})

	result, err := fix.handler.Execute(t.Context(), cmd)

	require.NoError(t, err)
	assert.False(t, result.Created)
	assert.Equal(t, "Mine", fix.stored(t, cmd).Proposal().Title().String())
}

func TestExecuteFilingManyAtOnceStoresOneAndEveryoneHearsItsId(t *testing.T) {
	fix := newFixture(t)
	const pushes = 20
	ids := make([]string, pushes)
	errs := make([]error, pushes)
	var group sync.WaitGroup
	for index := 0; index < pushes; index++ {
		cmd := commandWith(t, 42, "Add login", "abc123")
		group.Add(1)
		go func() {
			defer group.Done()
			result, err := fix.handler.Execute(context.Background(), cmd)
			ids[index], errs[index] = result.PleadingID, err
		}()
	}
	group.Wait()

	stored := fix.stored(t, commandWith(t, 42, "Add login", "abc123"))
	for index := range ids {
		require.NoError(t, errs[index])
		assert.Equal(t, stored.ID().String(), ids[index])
	}
	_, err := uuid.Parse(stored.ID().String())
	require.NoError(t, err)
}

func TestExecuteFilesAndAmendsAPullRequestWhoseRunWasRecordedUnderHEAD(t *testing.T) {
	repository := pleadingtest.NewRepository()
	runs := &fakeRuns{run: pleadingtest.Run(t, "abc123", "HEAD", pleadingtest.Moment), judged: true}
	handler := file.NewHandler(repository, runs, &fakeProjects{})
	first, err := file.NewCommand(pleadingtest.Tenant.String(), projectText, 5, "First", "alice", "feature", "main", "abc123", "HEAD")
	require.NoError(t, err)
	second, err := file.NewCommand(pleadingtest.Tenant.String(), projectText, 5, "Second", "alice", "feature", "main", "abc123", "HEAD")
	require.NoError(t, err)

	filed, err := handler.Execute(t.Context(), first)
	require.NoError(t, err)
	amended, err := handler.Execute(t.Context(), second)

	require.NoError(t, err)
	assert.True(t, filed.Created)
	assert.False(t, amended.Created)
	assert.Equal(t, filed.PleadingID, amended.PleadingID)
	stored, err := repository.FindByNumber(t.Context(), first.TenantID(), first.ProjectID(), first.Number())
	require.NoError(t, err)
	assert.Equal(t, "HEAD", stored.Run().Branch().String())
	assert.Equal(t, "feature", stored.Proposal().Source().String())
}

func TestExecuteFilesUnderTheProjectOfTheKeyGiven(t *testing.T) {
	repository := pleadingtest.NewRepository()
	runs := &fakeRuns{run: pleadingtest.Run(t, "abc123", "feature", pleadingtest.Moment), judged: true}
	projectID := projectvo.NewProjectID(uuid.New())
	projects := &fakeProjects{id: projectID}
	handler := file.NewHandler(repository, runs, projects)
	cmd, err := file.NewCommandByKey(pleadingtest.Tenant.String(), "core", 3, "Add login", "alice", "feature", "main", "abc123", "feature")
	require.NoError(t, err)

	result, err := handler.Execute(t.Context(), cmd)

	require.NoError(t, err)
	assert.True(t, result.Created)
	assert.Equal(t, "core", projects.asked)
	number, err := pleadingvo.NewNumber(3)
	require.NoError(t, err)
	stored, err := repository.FindByNumber(t.Context(), pleadingtest.Tenant, projectID, number)
	require.NoError(t, err)
	assert.Equal(t, result.PleadingID, stored.ID().String())
}

func TestExecuteOfAKeyThatDoesNotExistSaysThatTheProjectWasNotFoundAndFilesNothing(t *testing.T) {
	runs := &fakeRuns{run: pleadingtest.Run(t, "abc123", "feature", pleadingtest.Moment), judged: true}
	handler := file.NewHandler(pleadingtest.NewRepository(), runs, &fakeProjects{err: failure.New("project not found", failure.NotFound)})
	cmd, err := file.NewCommandByKey(pleadingtest.Tenant.String(), "core", 3, "Add login", "alice", "feature", "main", "abc123", "feature")
	require.NoError(t, err)

	_, err = handler.Execute(t.Context(), cmd)

	require.Error(t, err)
	assert.Equal(t, failure.NotFound, failure.Of(err))
	assert.Empty(t, runs.asked, "the run is not asked for a project that does not exist")
}
