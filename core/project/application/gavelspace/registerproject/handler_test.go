package registerproject_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/usegavel/gavel/core/project/projecttest"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/gavelspace/registerproject"
	"github.com/usegavel/gavel/core/project/application/getkeys"
	gavelspaceagg "github.com/usegavel/gavel/core/project/domain/aggregates/gavelspace"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var testTenantID = tenant.NewTenantID(uuid.MustParse(testTenant))

func keysOf(known ...projectvo.ProjectID) *getkeys.Handler {
	return getkeys.NewHandler(projecttest.NewKnownProjects(known...))
}

func command(t *testing.T, name string, project projectvo.ProjectID) registerproject.Command {
	t.Helper()
	cmd, err := registerproject.NewCommand(testTenant, name, project.String())
	require.NoError(t, err)
	return cmd
}

func storedProjects(t *testing.T, repo *projecttest.GavelspaceRepository, name string) []projectvo.ProjectID {
	t.Helper()
	stored, err := repo.FindByName(context.Background(), testTenantID, projecttest.GavelspaceID(t, name))
	require.NoError(t, err)
	return stored.Projects()
}

func TestHandlerRegistersAProjectOfTheOrganization(t *testing.T) {
	repo := projecttest.NewGavelspaceRepository()
	repo.Seed(t, testTenantID, "alpha")
	project := projectvo.NewProjectID(uuid.New())

	result, err := registerproject.NewHandler(repo, keysOf(project)).Execute(context.Background(), command(t, "alpha", project))

	require.NoError(t, err)
	require.Len(t, result.Events, 1)
	assert.Equal(t, gavelspaceagg.EventNameProjectAdded, result.Events[0].Name)
	require.Len(t, storedProjects(t, repo, "alpha"), 1)
}

func TestHandlerRefusesAProjectThatIsAlreadyThere(t *testing.T) {
	repo := projecttest.NewGavelspaceRepository()
	project := projectvo.NewProjectID(uuid.New())
	repo.Seed(t, testTenantID, "alpha", project)

	_, err := registerproject.NewHandler(repo, keysOf(project)).Execute(context.Background(), command(t, "alpha", project))

	require.ErrorIs(t, err, gavelspaceagg.ErrProjectAlreadyRegistered)
	assert.Len(t, storedProjects(t, repo, "alpha"), 1)
}

func TestHandlerRefusesAProjectThatIsNotInTheOrganizationWithItsOwnText(t *testing.T) {
	repo := projecttest.NewGavelspaceRepository()
	repo.Seed(t, testTenantID, "alpha")
	stranger := projectvo.NewProjectID(uuid.New())

	_, err := registerproject.NewHandler(repo, keysOf()).Execute(context.Background(), command(t, "alpha", stranger))

	require.ErrorIs(t, err, registerproject.ErrUnknownProject)
	require.NotErrorIs(t, err, gavelspaceagg.ErrGavelspaceNotFound)
	assert.Empty(t, storedProjects(t, repo, "alpha"))
}

func TestHandlerOfAGavelspaceThatIsNotThereIsNotFound(t *testing.T) {
	repo := projecttest.NewGavelspaceRepository()
	project := projectvo.NewProjectID(uuid.New())

	_, err := registerproject.NewHandler(repo, keysOf(project)).Execute(context.Background(), command(t, "alpha", project))

	require.ErrorIs(t, err, gavelspaceagg.ErrGavelspaceNotFound)
}

func TestTwelveRegisteredAtOnceAreAllKept(t *testing.T) {
	repo := projecttest.NewGavelspaceRepository()
	repo.Seed(t, testTenantID, "alpha")
	projects := make([]projectvo.ProjectID, 12)
	for index := range projects {
		projects[index] = projectvo.NewProjectID(uuid.New())
	}
	handler := registerproject.NewHandler(repo, keysOf(projects...))
	var group sync.WaitGroup
	failures := make(chan error, len(projects))
	for _, project := range projects {
		group.Add(1)
		go func() {
			defer group.Done()
			_, err := handler.Execute(context.Background(), command(t, "alpha", project))
			failures <- err
		}()
	}
	group.Wait()
	close(failures)

	for err := range failures {
		require.NoError(t, err)
	}
	assert.Len(t, storedProjects(t, repo, "alpha"), 12)
}

func TestHandlerReadsAgainWhenTheGavelspaceChangedMeanwhile(t *testing.T) {
	repo := projecttest.NewGavelspaceRepository()
	repo.Seed(t, testTenantID, "alpha")
	repo.ConflictOnNextSaves(1)
	project := projectvo.NewProjectID(uuid.New())

	_, err := registerproject.NewHandler(repo, keysOf(project)).Execute(context.Background(), command(t, "alpha", project))

	require.NoError(t, err)
	assert.Equal(t, 2, repo.SaveAttempts())
}

func TestHandlerSaysWhyItCouldNotCheckTheProject(t *testing.T) {
	repo := projecttest.NewGavelspaceRepository()
	repo.Seed(t, testTenantID, "alpha")
	projects := projecttest.NewKnownProjects()
	projects.Err = errors.New("projects store down")

	_, err := registerproject.NewHandler(repo, getkeys.NewHandler(projects)).Execute(context.Background(), command(t, "alpha", projectvo.NewProjectID(uuid.New())))

	require.ErrorContains(t, err, "check that project")
	require.ErrorContains(t, err, "projects store down")
}

func TestNewHandlerPanicsOnNilDependencies(t *testing.T) {
	assert.Panics(t, func() { registerproject.NewHandler(nil, keysOf()) })
	assert.Panics(t, func() { registerproject.NewHandler(projecttest.NewGavelspaceRepository(), nil) })
}

type tenantKeys struct {
	owner tenant.TenantID
	id    projectvo.ProjectID
	err   error
}

func (finder tenantKeys) KeysOf(_ context.Context, tenantID tenant.TenantID, projectIDs []projectvo.ProjectID) (map[string]string, error) {
	if finder.err != nil {
		return nil, finder.err
	}
	keys := map[string]string{}
	for _, id := range projectIDs {
		if id.Equal(finder.id) && tenantID.Equal(finder.owner) {
			keys[id.String()] = "core"
		}
	}
	return keys, nil
}

func TestHandlerRegistersOnlyAProjectOfTheOrganizationOfTheCommand(t *testing.T) {
	known := projectvo.NewProjectID(uuid.New())
	otherOrganization := tenant.NewTenantID(uuid.New())
	repo := projecttest.NewGavelspaceRepository()
	repo.Seed(t, testTenantID, "alpha")

	_, err := registerproject.NewHandler(repo, getkeys.NewHandler(tenantKeys{owner: otherOrganization, id: known})).Execute(context.Background(), command(t, "alpha", known))

	require.ErrorIs(t, err, registerproject.ErrUnknownProject)
	assert.Empty(t, storedProjects(t, repo, "alpha"))

	_, err = registerproject.NewHandler(repo, getkeys.NewHandler(tenantKeys{owner: testTenantID, id: known})).Execute(context.Background(), command(t, "alpha", known))

	require.NoError(t, err)
	assert.Len(t, storedProjects(t, repo, "alpha"), 1)
}

func TestHandlerRefusesAProjectTheOrganizationDoesNotHave(t *testing.T) {
	known := projectvo.NewProjectID(uuid.New())
	repo := projecttest.NewGavelspaceRepository()
	repo.Seed(t, testTenantID, "alpha")

	_, err := registerproject.NewHandler(repo, getkeys.NewHandler(tenantKeys{owner: testTenantID, id: known})).Execute(context.Background(), command(t, "alpha", projectvo.NewProjectID(uuid.New())))

	require.ErrorIs(t, err, registerproject.ErrUnknownProject)
}

func TestHandlerNamesTheProjectWhoseKeysItCouldNotAsk(t *testing.T) {
	repo := projecttest.NewGavelspaceRepository()
	repo.Seed(t, testTenantID, "alpha")
	project := projectvo.NewProjectID(uuid.New())

	_, err := registerproject.NewHandler(repo, getkeys.NewHandler(tenantKeys{err: errors.New("db down")})).Execute(context.Background(), command(t, "alpha", project))

	require.ErrorContains(t, err, "check that project "+project.String()+" exists")
	require.ErrorContains(t, err, "keys of project "+project.String())
	require.ErrorContains(t, err, "db down")
}
