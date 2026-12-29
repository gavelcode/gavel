package revisegavelspace_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/usegavel/gavel/core/project/projecttest"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/gavelspace/revisegavelspace"
	gavelspaceagg "github.com/usegavel/gavel/core/project/domain/aggregates/gavelspace"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var testTenant = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

func registering(project projectvo.ProjectID) revisegavelspace.Change {
	return func(gavelspace *gavelspaceagg.Gavelspace, now time.Time) (bool, error) {
		return true, gavelspace.Register(project, now)
	}
}

func TestReviseSavesWhatTheChangeDid(t *testing.T) {
	repo := projecttest.NewGavelspaceRepository()
	repo.Seed(t, testTenant, "alpha")
	project := projectvo.NewProjectID(uuid.New())

	revision, err := revisegavelspace.NewReviser(repo).Revise(context.Background(), testTenant, projecttest.GavelspaceID(t, "alpha"), registering(project))

	require.NoError(t, err)
	assert.Len(t, revision.Events, 1)
	assert.False(t, revision.Created)
	stored, err := repo.FindByName(context.Background(), testTenant, projecttest.GavelspaceID(t, "alpha"))
	require.NoError(t, err)
	assert.Len(t, stored.Projects(), 1)
}

func TestReviseOfAGavelspaceThatIsNotThereIsNotFound(t *testing.T) {
	repo := projecttest.NewGavelspaceRepository()

	_, err := revisegavelspace.NewReviser(repo).Revise(context.Background(), testTenant, projecttest.GavelspaceID(t, "alpha"), registering(projectvo.NewProjectID(uuid.New())))

	require.ErrorIs(t, err, gavelspaceagg.ErrGavelspaceNotFound)
}

func TestReviseReadsAgainAndKeepsBothWhenSomebodyElseSavedFirst(t *testing.T) {
	repo := projecttest.NewGavelspaceRepository()
	repo.Seed(t, testTenant, "alpha")
	repo.ConflictOnNextSaves(2)

	revision, err := revisegavelspace.NewReviser(repo).Revise(context.Background(), testTenant, projecttest.GavelspaceID(t, "alpha"), registering(projectvo.NewProjectID(uuid.New())))

	require.NoError(t, err)
	assert.Len(t, revision.Events, 1)
	assert.Equal(t, 3, repo.SaveAttempts())
}

func TestReviseGivesUpAfterTheMaximumOfAttemptsAndSaysSo(t *testing.T) {
	repo := projecttest.NewGavelspaceRepository()
	repo.Seed(t, testTenant, "alpha")
	repo.ConflictOnNextSaves(1000)

	_, err := revisegavelspace.NewReviser(repo).Revise(context.Background(), testTenant, projecttest.GavelspaceID(t, "alpha"), registering(projectvo.NewProjectID(uuid.New())))

	require.ErrorIs(t, err, gavelspaceagg.ErrConcurrentUpdate)
	assert.Equal(t, revisegavelspace.MaxAttempts, repo.SaveAttempts())
}

func TestReviseDoesNotSaveWhenTheChangeSaysNothingChanged(t *testing.T) {
	repo := projecttest.NewGavelspaceRepository()
	repo.Seed(t, testTenant, "alpha")
	nothing := func(*gavelspaceagg.Gavelspace, time.Time) (bool, error) { return false, nil }

	revision, err := revisegavelspace.NewReviser(repo).Revise(context.Background(), testTenant, projecttest.GavelspaceID(t, "alpha"), nothing)

	require.NoError(t, err)
	assert.Empty(t, revision.Events)
	assert.Equal(t, 0, repo.SaveAttempts())
}

func TestReviseDoesNotSaveWhenTheChangeIsRefused(t *testing.T) {
	repo := projecttest.NewGavelspaceRepository()
	repo.Seed(t, testTenant, "alpha")
	refused := errors.New("refused")

	_, err := revisegavelspace.NewReviser(repo).Revise(context.Background(), testTenant, projecttest.GavelspaceID(t, "alpha"),
		func(*gavelspaceagg.Gavelspace, time.Time) (bool, error) { return false, refused })

	require.ErrorIs(t, err, refused)
	assert.Equal(t, 0, repo.SaveAttempts())
}

func TestReviseOrCreateCreatesTheGavelspaceWhenItIsNotThere(t *testing.T) {
	repo := projecttest.NewGavelspaceRepository()
	project := projectvo.NewProjectID(uuid.New())

	revision, err := revisegavelspace.NewReviser(repo).ReviseOrCreate(context.Background(), testTenant, projecttest.GavelspaceID(t, "alpha"), registering(project))

	require.NoError(t, err)
	assert.True(t, revision.Created)
	assert.Len(t, revision.Events, 2)
	stored, err := repo.FindByName(context.Background(), testTenant, projecttest.GavelspaceID(t, "alpha"))
	require.NoError(t, err)
	assert.Len(t, stored.Projects(), 1)
}

func TestReviseOrCreateKeepsWhatIsThereAndDoesNotSayItCreated(t *testing.T) {
	repo := projecttest.NewGavelspaceRepository()
	existing := projectvo.NewProjectID(uuid.New())
	repo.Seed(t, testTenant, "alpha", existing)

	revision, err := revisegavelspace.NewReviser(repo).ReviseOrCreate(context.Background(), testTenant, projecttest.GavelspaceID(t, "alpha"), registering(projectvo.NewProjectID(uuid.New())))

	require.NoError(t, err)
	assert.False(t, revision.Created)
	stored, err := repo.FindByName(context.Background(), testTenant, projecttest.GavelspaceID(t, "alpha"))
	require.NoError(t, err)
	assert.Len(t, stored.Projects(), 2)
}

func TestReviseOrCreateReadsAgainWhenSomebodyCreatedItFirst(t *testing.T) {
	repo := projecttest.NewGavelspaceRepository()
	repo.CreateBeforeNextSave(t, testTenant, "alpha")
	project := projectvo.NewProjectID(uuid.New())

	revision, err := revisegavelspace.NewReviser(repo).ReviseOrCreate(context.Background(), testTenant, projecttest.GavelspaceID(t, "alpha"), registering(project))

	require.NoError(t, err)
	assert.False(t, revision.Created, "the other one created it")
	stored, err := repo.FindByName(context.Background(), testTenant, projecttest.GavelspaceID(t, "alpha"))
	require.NoError(t, err)
	require.Len(t, stored.Projects(), 1)
	assert.True(t, project.Equal(stored.Projects()[0]))
}

func TestNewReviserPanicsWithoutARepository(t *testing.T) {
	assert.Panics(t, func() { revisegavelspace.NewReviser(nil) })
}
