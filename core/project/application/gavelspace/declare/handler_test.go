package declare_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/usegavel/gavel/core/project/projecttest"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/project/application/gavelspace/declare"
	gavelspaceagg "github.com/usegavel/gavel/core/project/domain/aggregates/gavelspace"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var testTenantID = tenant.NewTenantID(uuid.MustParse(testTenant))

type fixture struct {
	repo     *projecttest.GavelspaceRepository
	projects *projecttest.KnownProjects
	ids      map[string]projectvo.ProjectID
	handler  *declare.Handler
}

func newFixture(t *testing.T, keys ...string) fixture {
	t.Helper()
	repo := projecttest.NewGavelspaceRepository()
	projects := projecttest.NewKnownProjects()
	ids := make(map[string]projectvo.ProjectID, len(keys))
	for _, key := range keys {
		ids[key] = projectvo.NewProjectID(uuid.New())
		projects.Know(key, ids[key])
	}
	return fixture{repo: repo, projects: projects, ids: ids, handler: declare.NewHandler(repo, projects)}
}

func (world fixture) declare(t *testing.T, name string, keys ...string) (declare.Result, error) {
	t.Helper()
	cmd, err := declare.NewCommand(testTenant, name, keys)
	require.NoError(t, err)
	result, err := world.handler.Execute(context.Background(), cmd)
	if err != nil {
		return result, fmt.Errorf("declare %s: %w", name, err)
	}
	return result, nil
}

func (world fixture) stored(t *testing.T, name string) []projectvo.ProjectID {
	t.Helper()
	found, err := world.repo.FindByName(context.Background(), testTenantID, projecttest.GavelspaceID(t, name))
	require.NoError(t, err)
	return found.Projects()
}

func TestDeclaringCreatesTheGavelspaceWithItsProjects(t *testing.T) {
	world := newFixture(t, "core", "cli")

	result, err := world.declare(t, "mono", "core", "cli")

	require.NoError(t, err)
	assert.True(t, result.Created)
	assert.Equal(t, []string{"core", "cli"}, result.Added)
	assert.Len(t, world.stored(t, "mono"), 2)
	require.Len(t, result.Events, 3)
	assert.Equal(t, gavelspaceagg.EventNameCreated, result.Events[0].Name)
}

func TestDeclaringAddsOnlyTheMissingOnesAndNeverRemoves(t *testing.T) {
	world := newFixture(t, "core", "cli", "web")
	world.repo.Seed(t, testTenantID, "mono", world.ids["core"], world.ids["web"])

	result, err := world.declare(t, "mono", "core", "cli")

	require.NoError(t, err)
	assert.False(t, result.Created)
	assert.Equal(t, []string{"cli"}, result.Added)
	assert.Len(t, world.stored(t, "mono"), 3)
}

func TestDeclaringWhatIsAlreadyThereChangesNothingAndSavesNothing(t *testing.T) {
	world := newFixture(t, "core")
	world.repo.Seed(t, testTenantID, "mono", world.ids["core"])

	result, err := world.declare(t, "mono", "core")

	require.NoError(t, err)
	assert.False(t, result.Created)
	assert.Empty(t, result.Added)
	assert.Empty(t, result.Events)
	assert.Equal(t, 0, world.repo.SaveAttempts())
}

func TestDeclaringAProjectOfAnotherOrganizationNamesItAndCreatesNothing(t *testing.T) {
	world := newFixture(t, "core")

	_, err := world.declare(t, "mono", "core", "ghost", "phantom")

	require.ErrorIs(t, err, declare.ErrUnknownProject)
	assert.Equal(t, failure.NotFound, failure.Of(err))
	require.ErrorContains(t, err, "ghost, phantom")
	_, findErr := world.repo.FindByName(context.Background(), testTenantID, projecttest.GavelspaceID(t, "mono"))
	require.ErrorIs(t, findErr, gavelspaceagg.ErrGavelspaceNotFound)
}

func TestTwoDeclarationsAtOnceBothEndWellAndKeepEveryProject(t *testing.T) {
	world := newFixture(t, "core", "cli", "web", "docs")
	var group sync.WaitGroup
	failures := make(chan error, 2)
	for _, keys := range [][]string{{"core", "cli", "web"}, {"cli", "web", "docs"}} {
		group.Add(1)
		go func() {
			defer group.Done()
			_, err := world.declare(t, "mono", keys...)
			failures <- err
		}()
	}
	group.Wait()
	close(failures)

	for err := range failures {
		require.NoError(t, err)
	}
	assert.Len(t, world.stored(t, "mono"), 4)
}

func TestTwentyDeclarationsAtOnceCreateItOnce(t *testing.T) {
	world := newFixture(t, "core")
	var group sync.WaitGroup
	results := make(chan declare.Result, 20)
	for range 20 {
		group.Add(1)
		go func() {
			defer group.Done()
			result, err := world.declare(t, "mono", "core")
			assert.NoError(t, err)
			results <- result
		}()
	}
	group.Wait()
	close(results)

	created := 0
	for result := range results {
		if result.Created {
			created++
		}
	}
	assert.Equal(t, 1, created)
	assert.Len(t, world.stored(t, "mono"), 1)
}

func TestHandlerSaysWhatFailed(t *testing.T) {
	world := newFixture(t, "core")
	world.projects.Err = errors.New("projects store down")
	_, err := world.declare(t, "mono", "core")
	require.ErrorContains(t, err, "projects store down")

	world = newFixture(t, "core")
	world.repo.SaveErr = errors.New("disk full")
	_, err = world.declare(t, "mono", "core")
	require.ErrorContains(t, err, "disk full")
}

func TestNewHandlerPanicsOnNilDependencies(t *testing.T) {
	assert.Panics(t, func() { declare.NewHandler(nil, projecttest.NewKnownProjects()) })
	assert.Panics(t, func() { declare.NewHandler(projecttest.NewGavelspaceRepository(), nil) })
}

func TestDeclaringAProjectThatBelongsToAnotherGavelspaceIsRefusedNamingBoth(t *testing.T) {
	world := newFixture(t, "core", "cli")
	world.repo.Seed(t, testTenantID, "shop", world.ids["core"])

	_, err := world.declare(t, "backend", "core", "cli")

	require.ErrorIs(t, err, gavelspaceagg.ErrProjectInAnotherGavelspace)
	assert.Equal(t, failure.Conflict, failure.Of(err))
	require.ErrorContains(t, err, "project core belongs to the gavelspace shop")
	_, findErr := world.repo.FindByName(context.Background(), testTenantID, projecttest.GavelspaceID(t, "backend"))
	require.ErrorIs(t, findErr, gavelspaceagg.ErrGavelspaceNotFound)
	assert.Len(t, world.stored(t, "shop"), 1)
}
