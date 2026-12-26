package registerproject_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/application/registerproject"
	gavelspaceagg "github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	"github.com/usegavel/gavel/core/gavelspace/gavelspacetest"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var testTenantID = tenant.NewTenantID(uuid.MustParse(testTenant))

func command(t *testing.T, name string, project projectvo.ProjectID) registerproject.Command {
	t.Helper()
	cmd, err := registerproject.NewCommand(testTenant, name, project.String())
	require.NoError(t, err)
	return cmd
}

func storedProjects(t *testing.T, repo *gavelspacetest.Repository, name string) []projectvo.ProjectID {
	t.Helper()
	stored, err := repo.FindByName(context.Background(), testTenantID, gavelspacetest.ID(t, name))
	require.NoError(t, err)
	return stored.Projects()
}

func TestHandlerRegistersAProjectOfTheOrganization(t *testing.T) {
	repo := gavelspacetest.NewRepository()
	repo.Seed(t, testTenantID, "alpha")
	project := projectvo.NewProjectID(uuid.New())

	result, err := registerproject.NewHandler(repo, gavelspacetest.NewKnownProjects(project)).Execute(context.Background(), command(t, "alpha", project))

	require.NoError(t, err)
	require.Len(t, result.Events, 1)
	assert.Equal(t, gavelspaceagg.EventNameProjectAdded, result.Events[0].Name)
	require.Len(t, storedProjects(t, repo, "alpha"), 1)
}

func TestHandlerRefusesAProjectThatIsAlreadyThere(t *testing.T) {
	repo := gavelspacetest.NewRepository()
	project := projectvo.NewProjectID(uuid.New())
	repo.Seed(t, testTenantID, "alpha", project)

	_, err := registerproject.NewHandler(repo, gavelspacetest.NewKnownProjects(project)).Execute(context.Background(), command(t, "alpha", project))

	require.ErrorIs(t, err, gavelspaceagg.ErrProjectAlreadyRegistered)
	assert.Len(t, storedProjects(t, repo, "alpha"), 1)
}

func TestHandlerRefusesAProjectThatIsNotInTheOrganizationWithItsOwnText(t *testing.T) {
	repo := gavelspacetest.NewRepository()
	repo.Seed(t, testTenantID, "alpha")
	stranger := projectvo.NewProjectID(uuid.New())

	_, err := registerproject.NewHandler(repo, gavelspacetest.NewKnownProjects()).Execute(context.Background(), command(t, "alpha", stranger))

	require.ErrorIs(t, err, registerproject.ErrUnknownProject)
	require.NotErrorIs(t, err, gavelspaceagg.ErrGavelspaceNotFound)
	assert.Empty(t, storedProjects(t, repo, "alpha"))
}

func TestHandlerOfAGavelspaceThatIsNotThereIsNotFound(t *testing.T) {
	repo := gavelspacetest.NewRepository()
	project := projectvo.NewProjectID(uuid.New())

	_, err := registerproject.NewHandler(repo, gavelspacetest.NewKnownProjects(project)).Execute(context.Background(), command(t, "alpha", project))

	require.ErrorIs(t, err, gavelspaceagg.ErrGavelspaceNotFound)
}

func TestTwelveRegisteredAtOnceAreAllKept(t *testing.T) {
	repo := gavelspacetest.NewRepository()
	repo.Seed(t, testTenantID, "alpha")
	projects := make([]projectvo.ProjectID, 12)
	for index := range projects {
		projects[index] = projectvo.NewProjectID(uuid.New())
	}
	handler := registerproject.NewHandler(repo, gavelspacetest.NewKnownProjects(projects...))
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
	repo := gavelspacetest.NewRepository()
	repo.Seed(t, testTenantID, "alpha")
	repo.ConflictOnNextSaves(1)
	project := projectvo.NewProjectID(uuid.New())

	_, err := registerproject.NewHandler(repo, gavelspacetest.NewKnownProjects(project)).Execute(context.Background(), command(t, "alpha", project))

	require.NoError(t, err)
	assert.Equal(t, 2, repo.SaveAttempts())
}

func TestHandlerSaysWhyItCouldNotCheckTheProject(t *testing.T) {
	repo := gavelspacetest.NewRepository()
	repo.Seed(t, testTenantID, "alpha")
	projects := gavelspacetest.NewKnownProjects()
	projects.Err = errors.New("projects store down")

	_, err := registerproject.NewHandler(repo, projects).Execute(context.Background(), command(t, "alpha", projectvo.NewProjectID(uuid.New())))

	require.ErrorContains(t, err, "check that project")
	require.ErrorContains(t, err, "projects store down")
}

func TestNewHandlerPanicsOnNilDependencies(t *testing.T) {
	assert.Panics(t, func() { registerproject.NewHandler(nil, gavelspacetest.NewKnownProjects()) })
	assert.Panics(t, func() { registerproject.NewHandler(gavelspacetest.NewRepository(), nil) })
}
