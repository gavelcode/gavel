package memory_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/language"
	"github.com/usegavel/gavel/core/project/infrastructure/memory"
	"github.com/usegavel/gavel/core/project/projecttest"
)

var testTenantID = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

func TestProjectRepositorySaveAndFindByID(t *testing.T) {
	repo := memory.NewProjectRepository()
	ctx := context.Background()

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//backend/..."), projecttest.Moment)
	require.NoError(t, err)

	require.NoError(t, repo.Save(ctx, project))

	found, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)
	assert.Equal(t, project.ID(), found.ID())
	assert.Equal(t, "backend", found.Name().String())
}

func TestProjectRepositoryFindByIDNotFound(t *testing.T) {
	repo := memory.NewProjectRepository()
	ctx := context.Background()
	id := valueobjects.NewProjectID(uuid.New())
	_, err := repo.FindByID(ctx, testTenantID, id)
	require.ErrorIs(t, err, projectagg.ErrProjectNotFound)
	assert.Equal(t, failure.NotFound, failure.Of(err))
}

func TestProjectRepositorySaveRefusesAnotherProjectOfTheTenantWithTheSameKey(t *testing.T) {
	repo := memory.NewProjectRepository()
	ctx := context.Background()
	first, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "shared"), projecttest.Name(t, "One"), projecttest.TargetPattern(t, "//one/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, first))
	second, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "shared"), projecttest.Name(t, "Two"), projecttest.TargetPattern(t, "//two/..."), projecttest.Moment)
	require.NoError(t, err)

	err = repo.Save(ctx, second)

	require.ErrorIs(t, err, projectagg.ErrDuplicateProjectKey)
	assert.Equal(t, failure.Conflict, failure.Of(err))
	_, err = repo.FindByID(ctx, testTenantID, second.ID())
	assert.ErrorIs(t, err, projectagg.ErrProjectNotFound)
}

func TestProjectRepositorySaveAllowsTheSameKeyInAnotherTenant(t *testing.T) {
	repo := memory.NewProjectRepository()
	ctx := context.Background()
	otherTenant := tenant.NewTenantID(uuid.MustParse("33333333-3333-3333-3333-333333333333"))
	first, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "shared"), projecttest.Name(t, "One"), projecttest.TargetPattern(t, "//one/..."), projecttest.Moment)
	require.NoError(t, err)
	second, err := projectagg.NewProject(otherTenant, projecttest.Key(t, "shared"), projecttest.Name(t, "Two"), projecttest.TargetPattern(t, "//two/..."), projecttest.Moment)
	require.NoError(t, err)

	require.NoError(t, repo.Save(ctx, first))
	require.NoError(t, repo.Save(ctx, second))
}

func TestProjectRepositorySaveKeepsAProjectUpdatableUnderItsOwnKey(t *testing.T) {
	repo := memory.NewProjectRepository()
	ctx := context.Background()
	project := newProject(t)
	require.NoError(t, repo.Save(ctx, project))
	stored, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)

	require.NoError(t, repo.Save(ctx, stored))
}

func TestProjectRepositorySaveStoresANewProjectAtVersionOne(t *testing.T) {
	repo := memory.NewProjectRepository()
	ctx := context.Background()
	project := newProject(t)
	require.Equal(t, 0, project.Version())

	require.NoError(t, repo.Save(ctx, project))

	found, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)
	assert.Equal(t, 1, found.Version())
	assert.Equal(t, "//backend/...", found.Pattern().String())
}

func TestProjectRepositorySaveAdvancesTheVersionOfAChangedProject(t *testing.T) {
	repo := memory.NewProjectRepository()
	ctx := context.Background()
	created := newProject(t)
	require.NoError(t, repo.Save(ctx, created))
	stored, err := repo.FindByID(ctx, testTenantID, created.ID())
	require.NoError(t, err)

	gate := mustGate(t)
	require.True(t, projecttest.EnforceGate(t, &stored, gate, time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, stored))

	found, err := repo.FindByID(ctx, testTenantID, stored.ID())
	require.NoError(t, err)
	assert.Equal(t, 2, found.Version())
	assert.True(t, gate.Equal(found.GatePolicy()))
}

func TestProjectRepositorySaveRejectsTheSecondWriterOfAStaleCopy(t *testing.T) {
	repo := memory.NewProjectRepository()
	ctx := context.Background()
	created := newProject(t)
	require.NoError(t, repo.Save(ctx, created))
	gateEditor, err := repo.FindByID(ctx, testTenantID, created.ID())
	require.NoError(t, err)
	languageEditor, err := repo.FindByID(ctx, testTenantID, created.ID())
	require.NoError(t, err)

	gate := mustGate(t)
	projecttest.EnforceGate(t, &gateEditor, gate, time.Now().UTC())
	projecttest.AdoptLanguages(t, &languageEditor, []language.Language{mustLanguage(t, "go")}, time.Now().UTC())

	require.NoError(t, repo.Save(ctx, gateEditor))
	err = repo.Save(ctx, languageEditor)

	require.Error(t, err)
	require.ErrorIs(t, err, projectagg.ErrConcurrentUpdate)
	assert.Equal(t, failure.Conflict, failure.Of(err))
	found, err := repo.FindByID(ctx, testTenantID, created.ID())
	require.NoError(t, err)
	assert.True(t, gate.Equal(found.GatePolicy()), "the first change survives")
	assert.Empty(t, found.Languages())
}

func TestProjectRepositorySaveRejectsCreatingAProjectThatAlreadyExists(t *testing.T) {
	repo := memory.NewProjectRepository()
	ctx := context.Background()
	project := newProject(t)
	require.NoError(t, repo.Save(ctx, project))

	err := repo.Save(ctx, project)

	assert.ErrorIs(t, err, projectagg.ErrConcurrentUpdate)
}

func TestProjectRepositorySaveRejectsUpdatingAProjectThatWasNeverStored(t *testing.T) {
	repo := memory.NewProjectRepository()
	stored := storedProject(t)

	err := repo.Save(context.Background(), stored)

	assert.ErrorIs(t, err, projectagg.ErrConcurrentUpdate)
}

func TestProjectRepositoryKeepsEveryPartOfTheProjectAndNoPendingEvents(t *testing.T) {
	repo := memory.NewProjectRepository()
	ctx := context.Background()
	project := newProject(t)
	projecttest.AdoptLanguages(t, &project, []language.Language{mustLanguage(t, "go"), mustLanguage(t, "java")}, time.Now().UTC())
	gate := mustGate(t)
	projecttest.EnforceGate(t, &project, gate, time.Now().UTC())
	require.NoError(t, repo.Save(ctx, project))

	found, err := repo.FindByID(ctx, testTenantID, project.ID())

	require.NoError(t, err)
	assert.Equal(t, "//backend/...", found.Pattern().String())
	assert.Equal(t, []language.Language{mustLanguage(t, "go"), mustLanguage(t, "java")}, found.Languages())
	assert.True(t, gate.Equal(found.GatePolicy()))
	assert.Empty(t, found.Events(), "a stored project carries no pending events")
}
func newProject(t *testing.T) projectagg.Project {
	t.Helper()
	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//backend/..."), projecttest.Moment)
	require.NoError(t, err)
	return project
}

func storedProject(t *testing.T) projectagg.Project {
	t.Helper()
	project := newProject(t)
	stored, err := projectagg.ReconstituteProject(project.ID(), testTenantID, project.Key(), project.Name(), project.DefaultBranch(), project.Pattern(), project.Languages(), project.GatePolicy(), project.GateDecided(), nil, 1)
	require.NoError(t, err)
	return stored
}

func mustGate(t *testing.T) gatepolicy.Policy {
	t.Helper()
	rule, err := gatepolicy.NewRule("code_quality", gatepolicy.StrategyZeroTolerance)
	require.NoError(t, err)
	policy, err := gatepolicy.NewPolicy([]gatepolicy.Rule{rule})
	require.NoError(t, err)
	return policy
}

func mustLanguage(t *testing.T, name string) language.Language {
	t.Helper()
	lang, err := language.NewLanguage(name)
	require.NoError(t, err)
	return lang
}

func TestProjectRepositoryKeepsTheBranchesTheProjectFollowedBefore(t *testing.T) {
	repo := memory.NewProjectRepository()
	ctx := context.Background()
	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "former"), projecttest.Name(t, "former"), projecttest.TargetPattern(t, "//former/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, project))
	stored, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)
	for _, name := range []string{"trunk", "dev"} {
		branch, err := valueobjects.NewBranch(name)
		require.NoError(t, err)
		_, err = stored.FollowDefaultBranch(branch, projecttest.Moment)
		require.NoError(t, err)
	}
	require.NoError(t, repo.Save(ctx, stored))

	found, err := repo.FindByID(ctx, testTenantID, project.ID())

	require.NoError(t, err)
	former := found.FormerDefaultBranches()
	require.Len(t, former, 2)
	assert.Equal(t, "trunk", former[0].String())
	assert.Equal(t, "main", former[1].String())
}

func TestProjectRepositoryFindByKeyOfTheTenant(t *testing.T) {
	repo := memory.NewProjectRepository()
	ctx := context.Background()
	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//backend/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, project))

	found, err := repo.FindByKey(ctx, testTenantID, projecttest.Key(t, "backend"))

	require.NoError(t, err)
	assert.Equal(t, project.ID(), found.ID())
}

func TestProjectRepositoryFindByKeyDoesNotSeeTheProjectsOfAnotherTenant(t *testing.T) {
	repo := memory.NewProjectRepository()
	ctx := context.Background()
	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//backend/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, project))

	_, err = repo.FindByKey(ctx, tenant.NewTenantID(uuid.New()), projecttest.Key(t, "backend"))
	require.ErrorIs(t, err, projectagg.ErrProjectNotFound)

	_, err = repo.FindByKey(ctx, testTenantID, projecttest.Key(t, "missing"))
	require.ErrorIs(t, err, projectagg.ErrProjectNotFound)
	assert.Equal(t, failure.NotFound, failure.Of(err))
}
