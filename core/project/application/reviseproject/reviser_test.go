package reviseproject_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/reviseproject"
	"github.com/usegavel/gavel/core/project/domain/aggregates"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/language"
	"github.com/usegavel/gavel/core/project/projecttest"
)

var testTenant = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

type versionedRepo struct {
	mu         sync.Mutex
	stored     aggregates.Project
	finds      int
	saves      int
	findErr    error
	saveErr    error
	beforeSave func(attempt int, stored aggregates.Project) aggregates.Project
}

func (r *versionedRepo) FindByID(_ context.Context, _ tenant.TenantID, _ valueobjects.ProjectID) (aggregates.Project, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.finds++
	if r.findErr != nil {
		return aggregates.Project{}, r.findErr
	}
	return r.stored, nil
}

func (r *versionedRepo) Save(_ context.Context, project aggregates.Project) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.saves++
	if r.saveErr != nil {
		return r.saveErr
	}
	if r.beforeSave != nil {
		r.stored = r.beforeSave(r.saves, r.stored)
	}
	if project.Version() != r.stored.Version() {
		return aggregates.ErrConcurrentUpdate
	}
	next, err := aggregates.ReconstituteProject(project.ID(), project.TenantID(), project.Key(), project.Name(), project.DefaultBranch(), project.Scope(), project.Tooling(), project.GatePolicy(), project.Policy(), project.Version()+1)
	if err != nil {
		return fmt.Errorf("advance version: %w", err)
	}
	r.stored = next
	return nil
}

func (r *versionedRepo) FindByName(context.Context, tenant.TenantID, string) (aggregates.Project, error) {
	return aggregates.Project{}, errors.New("unused")
}

func (r *versionedRepo) FindByKey(context.Context, tenant.TenantID, string) (aggregates.Project, error) {
	return aggregates.Project{}, errors.New("unused")
}

func seeded(t *testing.T) *versionedRepo {
	t.Helper()
	created, err := aggregates.NewProject(testTenant, projecttest.Key(t, "svc"), projecttest.Name(t, "svc"), projecttest.TargetPattern(t, "//svc/..."))
	require.NoError(t, err)
	stored, err := aggregates.ReconstituteProject(created.ID(), testTenant, created.Key(), created.Name(), created.DefaultBranch(), created.Scope(), created.Tooling(), created.GatePolicy(), nil, 1)
	require.NoError(t, err)
	return &versionedRepo{stored: stored}
}

func rivalAdoptsGo(t *testing.T) func(int, aggregates.Project) aggregates.Project {
	t.Helper()
	golang, err := language.NewLanguage("go")
	require.NoError(t, err)
	return func(_ int, stored aggregates.Project) aggregates.Project {
		rival := stored
		rival.AdoptLanguages([]language.Language{golang}, time.Now().UTC())
		rival.ClearEvents()
		next, err := aggregates.ReconstituteProject(rival.ID(), rival.TenantID(), rival.Key(), rival.Name(), rival.DefaultBranch(), rival.Scope(), rival.Tooling(), rival.GatePolicy(), nil, rival.Version()+1)
		require.NoError(t, err)
		return next
	}
}

func strictGate(t *testing.T) gatepolicy.Policy {
	t.Helper()
	rule, err := gatepolicy.NewRule("code_quality", gatepolicy.StrategyZeroTolerance)
	require.NoError(t, err)
	policy, err := gatepolicy.NewPolicy([]gatepolicy.Rule{rule})
	require.NoError(t, err)
	return policy
}

func enforceStrictGate(t *testing.T) reviseproject.Change {
	t.Helper()
	gate := strictGate(t)
	return func(project *aggregates.Project, now time.Time) (bool, error) {
		return project.EnforceGate(gate, now), nil
	}
}

func TestReviseSavesTheChangeAndDrainsTheEvents(t *testing.T) {
	repo := seeded(t)
	reviser := reviseproject.NewReviser(repo)

	revision, err := reviser.Revise(context.Background(), testTenant, repo.stored.ID(), enforceStrictGate(t))

	require.NoError(t, err)
	assert.True(t, revision.Changed)
	require.Len(t, revision.Events, 1)
	assert.Equal(t, aggregates.EventNameQualityGateUpdated, revision.Events[0].Name)
	assert.Len(t, repo.stored.GatePolicy().Rules(), 1)
	assert.Empty(t, repo.stored.Events())
	assert.Equal(t, 1, repo.saves)
}

func TestReviseDoesNotSaveWhenTheChangeAppliesNothing(t *testing.T) {
	repo := seeded(t)
	reviser := reviseproject.NewReviser(repo)
	noChange := func(*aggregates.Project, time.Time) (bool, error) { return false, nil }

	revision, err := reviser.Revise(context.Background(), testTenant, repo.stored.ID(), noChange)

	require.NoError(t, err)
	assert.False(t, revision.Changed)
	assert.Empty(t, revision.Events)
	assert.Equal(t, 0, repo.saves)
}

func TestReviseReloadsAndAppliesTheSameChangeAgainAfterAConflict(t *testing.T) {
	repo := seeded(t)
	repo.beforeSave = func(attempt int, stored aggregates.Project) aggregates.Project {
		if attempt == 1 {
			return rivalAdoptsGo(t)(attempt, stored)
		}
		return stored
	}
	reviser := reviseproject.NewReviser(repo)

	revision, err := reviser.Revise(context.Background(), testTenant, repo.stored.ID(), enforceStrictGate(t))

	require.NoError(t, err)
	assert.True(t, revision.Changed)
	assert.Equal(t, 2, repo.finds)
	assert.Equal(t, 2, repo.saves)
	assert.Len(t, repo.stored.GatePolicy().Rules(), 1, "the change survives")
	assert.Len(t, repo.stored.Languages(), 1, "the rival change survives")
	assert.Len(t, revision.Events, 1)
}

func TestReviseGivesUpAfterThreeAttemptsWithTheConflict(t *testing.T) {
	repo := seeded(t)
	repo.beforeSave = rivalAdoptsGo(t)
	reviser := reviseproject.NewReviser(repo)

	_, err := reviser.Revise(context.Background(), testTenant, repo.stored.ID(), enforceStrictGate(t))

	require.Error(t, err)
	require.ErrorIs(t, err, aggregates.ErrConcurrentUpdate)
	assert.Equal(t, 3, repo.finds)
	assert.Equal(t, 3, repo.saves)
}

func TestReviseDoesNotRetryOtherSaveErrors(t *testing.T) {
	repo := seeded(t)
	repo.saveErr = errors.New("disk full")
	reviser := reviseproject.NewReviser(repo)

	_, err := reviser.Revise(context.Background(), testTenant, repo.stored.ID(), enforceStrictGate(t))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "save project")
	assert.Contains(t, err.Error(), "disk full")
	assert.Equal(t, 1, repo.saves)
}

func TestReviseReportsAProjectThatCannotBeLoaded(t *testing.T) {
	repo := seeded(t)
	repo.findErr = errors.New("gone")
	reviser := reviseproject.NewReviser(repo)

	_, err := reviser.Revise(context.Background(), testTenant, repo.stored.ID(), enforceStrictGate(t))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "load project")
	assert.Equal(t, 0, repo.saves)
}

func TestReviseReturnsTheErrorOfTheChangeWithoutSaving(t *testing.T) {
	repo := seeded(t)
	reviser := reviseproject.NewReviser(repo)
	rejected := errors.New("rejected by the domain")
	failing := func(*aggregates.Project, time.Time) (bool, error) { return false, rejected }

	_, err := reviser.Revise(context.Background(), testTenant, repo.stored.ID(), failing)

	require.ErrorIs(t, err, rejected)
	assert.Equal(t, 0, repo.saves)
}

func TestNewReviserRejectsNilRepository(t *testing.T) {
	assert.Panics(t, func() { reviseproject.NewReviser(nil) })
}
