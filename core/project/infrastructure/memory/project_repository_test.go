package memory_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/domain/aggregates"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/language"
	"github.com/usegavel/gavel/core/project/infrastructure/memory"
	"github.com/usegavel/gavel/core/project/projecttest"
	"github.com/usegavel/gavel/core/shared/domain/failure"
)

var testTenantID = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

func TestProjectRepositorySaveAndFindByID(t *testing.T) {
	repo := memory.NewProjectRepository()
	ctx := context.Background()

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//backend/..."))
	require.NoError(t, err)

	require.NoError(t, repo.Save(ctx, project))

	found, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)
	assert.Equal(t, project.ID(), found.ID())
	assert.Equal(t, "backend", found.Name())
}

func TestProjectRepositorySaveAndFindByName(t *testing.T) {
	repo := memory.NewProjectRepository()
	ctx := context.Background()

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//backend/..."))
	require.NoError(t, err)

	require.NoError(t, repo.Save(ctx, project))

	found, err := repo.FindByName(ctx, testTenantID, "backend")
	require.NoError(t, err)
	assert.Equal(t, project.ID(), found.ID())
}

func TestProjectRepositoryFindByIDNotFound(t *testing.T) {
	repo := memory.NewProjectRepository()
	ctx := context.Background()
	id := valueobjects.NewProjectID(uuid.New())
	_, err := repo.FindByID(ctx, testTenantID, id)
	assert.ErrorIs(t, err, memory.ErrProjectNotFound)
}

func TestProjectRepositorySaveAndFindByKey(t *testing.T) {
	repo := memory.NewProjectRepository()
	ctx := context.Background()

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//backend/..."))
	require.NoError(t, err)

	require.NoError(t, repo.Save(ctx, project))

	found, err := repo.FindByKey(ctx, testTenantID, "backend")
	require.NoError(t, err)
	assert.Equal(t, project.ID(), found.ID())
}

func TestProjectRepositoryFindByKeyNotFound(t *testing.T) {
	repo := memory.NewProjectRepository()
	ctx := context.Background()

	_, err := repo.FindByKey(ctx, testTenantID, "nonexistent")
	assert.ErrorIs(t, err, memory.ErrProjectNotFound)
}

func TestProjectRepositoryFindByNameNotFound(t *testing.T) {
	repo := memory.NewProjectRepository()
	ctx := context.Background()

	_, err := repo.FindByName(ctx, testTenantID, "nonexistent")
	assert.ErrorIs(t, err, memory.ErrProjectNotFound)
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
	assert.Equal(t, "//backend/...", found.TargetPattern())
}

func TestProjectRepositorySaveAdvancesTheVersionOfAChangedProject(t *testing.T) {
	repo := memory.NewProjectRepository()
	ctx := context.Background()
	require.NoError(t, repo.Save(ctx, newProject(t)))
	stored, err := repo.FindByKey(ctx, testTenantID, "backend")
	require.NoError(t, err)

	gate := mustGate(t)
	require.True(t, stored.EnforceGate(gate, time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, stored))

	found, err := repo.FindByID(ctx, testTenantID, stored.ID())
	require.NoError(t, err)
	assert.Equal(t, 2, found.Version())
	assert.True(t, gate.Equal(found.GatePolicy()))
}

func TestProjectRepositorySaveRejectsTheSecondWriterOfAStaleCopy(t *testing.T) {
	repo := memory.NewProjectRepository()
	ctx := context.Background()
	require.NoError(t, repo.Save(ctx, newProject(t)))
	gateEditor, err := repo.FindByKey(ctx, testTenantID, "backend")
	require.NoError(t, err)
	languageEditor, err := repo.FindByKey(ctx, testTenantID, "backend")
	require.NoError(t, err)

	gate := mustGate(t)
	gateEditor.EnforceGate(gate, time.Now().UTC())
	languageEditor.AdoptLanguages([]language.Language{mustLanguage(t, "go")}, time.Now().UTC())

	require.NoError(t, repo.Save(ctx, gateEditor))
	err = repo.Save(ctx, languageEditor)

	require.Error(t, err)
	require.ErrorIs(t, err, aggregates.ErrConcurrentUpdate)
	assert.Equal(t, failure.Conflict, failure.Of(err))
	found, err := repo.FindByKey(ctx, testTenantID, "backend")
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

	assert.ErrorIs(t, err, aggregates.ErrConcurrentUpdate)
}

func TestProjectRepositorySaveRejectsUpdatingAProjectThatWasNeverStored(t *testing.T) {
	repo := memory.NewProjectRepository()
	stored := storedProject(t)

	err := repo.Save(context.Background(), stored)

	assert.ErrorIs(t, err, aggregates.ErrConcurrentUpdate)
}

func TestProjectRepositoryKeepsWhatTheProjectCarriesBeyondTheDatabase(t *testing.T) {
	repo := memory.NewProjectRepository()
	ctx := context.Background()
	project := newProject(t)
	scope, err := valueobjects.NewScope(projecttest.TargetPattern(t, "//backend/..."), []valueobjects.TargetPattern{projecttest.TargetPattern(t, "//backend/gen/...")})
	require.NoError(t, err)
	require.NoError(t, project.Rescope(scope, time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, project))

	found, err := repo.FindByID(ctx, testTenantID, project.ID())

	require.NoError(t, err)
	assert.Equal(t, []string{"//backend/gen/..."}, found.ExcludePatterns())
	assert.Empty(t, found.Events(), "a stored project carries no pending events")
}

func newProject(t *testing.T) aggregates.Project {
	t.Helper()
	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//backend/..."))
	require.NoError(t, err)
	return project
}

func storedProject(t *testing.T) aggregates.Project {
	t.Helper()
	project := newProject(t)
	stored, err := aggregates.ReconstituteProject(project.ID(), testTenantID, project.Key(), project.Name(), project.DefaultBranch(), project.Scope(), project.Tooling(), project.GatePolicy(), nil, 1)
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
