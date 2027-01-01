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

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/reviseproject"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/language"
	"github.com/usegavel/gavel/core/project/projecttest"
)

var testTenant = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

type versionedRepo struct {
	mu         sync.Mutex
	stored     projectagg.Project
	finds      int
	saves      int
	findErr    error
	saveErr    error
	beforeSave func(attempt int, stored projectagg.Project) projectagg.Project
}

func (r *versionedRepo) FindByID(_ context.Context, _ tenant.TenantID, _ valueobjects.ProjectID) (projectagg.Project, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.finds++
	if r.findErr != nil {
		return projectagg.Project{}, r.findErr
	}
	return r.stored, nil
}

func (r *versionedRepo) FindByKey(_ context.Context, _ tenant.TenantID, key valueobjects.Key) (projectagg.Project, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.finds++
	if r.findErr != nil {
		return projectagg.Project{}, r.findErr
	}
	if !r.stored.Key().Equal(key) {
		return projectagg.Project{}, fmt.Errorf("%w: %s", projectagg.ErrProjectNotFound, key)
	}
	return r.stored, nil
}

func (r *versionedRepo) Save(_ context.Context, project projectagg.Project) error {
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
		return projectagg.ErrConcurrentUpdate
	}
	next, err := projectagg.ReconstituteProject(project.ID(), project.TenantID(), project.Key(), project.Name(), project.DefaultBranch(), project.Pattern(), project.Languages(), project.GatePolicy(), project.GateDecided(), project.FormerDefaultBranches(), project.Version()+1)
	if err != nil {
		return fmt.Errorf("advance version: %w", err)
	}
	r.stored = next
	return nil
}

func seeded(t *testing.T) *versionedRepo {
	t.Helper()
	created, err := projectagg.NewProject(testTenant, projecttest.Key(t, "svc"), projecttest.Name(t, "svc"), projecttest.TargetPattern(t, "//svc/..."), projecttest.Moment)
	require.NoError(t, err)
	stored, err := projectagg.ReconstituteProject(created.ID(), testTenant, created.Key(), created.Name(), created.DefaultBranch(), created.Pattern(), created.Languages(), created.GatePolicy(), created.GateDecided(), nil, 1)
	require.NoError(t, err)
	return &versionedRepo{stored: stored}
}

func rivalAdoptsGo(t *testing.T) func(int, projectagg.Project) projectagg.Project {
	t.Helper()
	golang, err := language.NewLanguage("go")
	require.NoError(t, err)
	return func(_ int, stored projectagg.Project) projectagg.Project {
		rival := stored
		projecttest.AdoptLanguages(t, &rival, []language.Language{golang}, time.Now().UTC())
		rival.ClearEvents()
		next, err := projectagg.ReconstituteProject(rival.ID(), rival.TenantID(), rival.Key(), rival.Name(), rival.DefaultBranch(), rival.Pattern(), rival.Languages(), rival.GatePolicy(), rival.GateDecided(), rival.FormerDefaultBranches(), rival.Version()+1)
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
	return func(project *projectagg.Project, now time.Time) (bool, error) {
		return project.EnforceGate(gate, now)
	}
}

func TestReviseSavesTheChangeAndDrainsTheEvents(t *testing.T) {
	repo := seeded(t)
	reviser := reviseproject.NewReviser(repo)

	revision, err := reviser.Revise(context.Background(), testTenant, reviseproject.ByID(repo.stored.ID()), projectagg.PartQualityGate, enforceStrictGate(t))

	require.NoError(t, err)
	assert.NotEmpty(t, revision.Events)
	require.Len(t, revision.Events, 1)
	assert.Equal(t, projectagg.EventNameQualityGateUpdated, revision.Events[0].Name)
	assert.Len(t, repo.stored.GatePolicy().Rules(), 1)
	assert.Empty(t, repo.stored.Events())
	assert.Equal(t, 1, repo.saves)
}

func TestReviseDoesNotSaveWhenTheChangeAppliesNothing(t *testing.T) {
	repo := seeded(t)
	reviser := reviseproject.NewReviser(repo)
	noChange := func(*projectagg.Project, time.Time) (bool, error) { return false, nil }

	revision, err := reviser.Revise(context.Background(), testTenant, reviseproject.ByID(repo.stored.ID()), projectagg.PartQualityGate, noChange)

	require.NoError(t, err)
	assert.Empty(t, revision.Events)
	assert.Empty(t, revision.Events)
	assert.Equal(t, 0, repo.saves)
}

func TestReviseReloadsAndAppliesTheSameChangeAgainAfterAConflict(t *testing.T) {
	repo := seeded(t)
	repo.beforeSave = func(attempt int, stored projectagg.Project) projectagg.Project {
		if attempt == 1 {
			return rivalAdoptsGo(t)(attempt, stored)
		}
		return stored
	}
	reviser := reviseproject.NewReviser(repo)

	revision, err := reviser.Revise(context.Background(), testTenant, reviseproject.ByID(repo.stored.ID()), projectagg.PartQualityGate, enforceStrictGate(t))

	require.NoError(t, err)
	assert.NotEmpty(t, revision.Events)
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

	_, err := reviser.Revise(context.Background(), testTenant, reviseproject.ByID(repo.stored.ID()), projectagg.PartQualityGate, enforceStrictGate(t))

	require.Error(t, err)
	require.ErrorIs(t, err, projectagg.ErrConcurrentUpdate)
	assert.Equal(t, 3, repo.finds)
	assert.Equal(t, 3, repo.saves)
}

func TestReviseDoesNotRetryOtherSaveErrors(t *testing.T) {
	repo := seeded(t)
	repo.saveErr = errors.New("disk full")
	reviser := reviseproject.NewReviser(repo)

	_, err := reviser.Revise(context.Background(), testTenant, reviseproject.ByID(repo.stored.ID()), projectagg.PartQualityGate, enforceStrictGate(t))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "save project")
	assert.Contains(t, err.Error(), "disk full")
	assert.Equal(t, 1, repo.saves)
}

func TestReviseReportsAProjectThatCannotBeLoaded(t *testing.T) {
	repo := seeded(t)
	repo.findErr = errors.New("gone")
	reviser := reviseproject.NewReviser(repo)

	_, err := reviser.Revise(context.Background(), testTenant, reviseproject.ByID(repo.stored.ID()), projectagg.PartQualityGate, enforceStrictGate(t))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "load project")
	assert.Equal(t, 0, repo.saves)
}

func TestReviseReturnsTheErrorOfTheChangeWithoutSaving(t *testing.T) {
	repo := seeded(t)
	reviser := reviseproject.NewReviser(repo)
	rejected := errors.New("rejected by the domain")
	failing := func(*projectagg.Project, time.Time) (bool, error) { return false, rejected }

	_, err := reviser.Revise(context.Background(), testTenant, reviseproject.ByID(repo.stored.ID()), projectagg.PartQualityGate, failing)

	require.ErrorIs(t, err, rejected)
	assert.Equal(t, 0, repo.saves)
}

func TestNewReviserRejectsNilRepository(t *testing.T) {
	assert.Panics(t, func() { reviseproject.NewReviser(nil) })
}

func TestReviseLoadsTheProjectByKeyWhenTheKeyIsGiven(t *testing.T) {
	repo := seeded(t)
	reviser := reviseproject.NewReviser(repo)

	revision, err := reviser.Revise(context.Background(), testTenant, reviseproject.ByKey(projecttest.Key(t, "svc")), projectagg.PartQualityGate, enforceStrictGate(t))

	require.NoError(t, err)
	assert.Len(t, revision.Events, 1)
	assert.Len(t, repo.stored.GatePolicy().Rules(), 1)
}

func TestReviseOfAKeyThatDoesNotExistIsNotFound(t *testing.T) {
	repo := seeded(t)
	reviser := reviseproject.NewReviser(repo)

	_, err := reviser.Revise(context.Background(), testTenant, reviseproject.ByKey(projecttest.Key(t, "other")), projectagg.PartQualityGate, enforceStrictGate(t))

	require.ErrorIs(t, err, projectagg.ErrProjectNotFound)
	assert.Equal(t, 0, repo.saves)
}

func rivalEnforcesAnotherGate(t *testing.T, maxErrors int) func(int, projectagg.Project) projectagg.Project {
	t.Helper()
	return func(_ int, stored projectagg.Project) projectagg.Project {
		rival := stored
		_, err := rival.EnforceGate(gateOf(t, maxErrors), time.Now().UTC())
		require.NoError(t, err)
		rival.ClearEvents()
		next, err := projectagg.ReconstituteProject(rival.ID(), rival.TenantID(), rival.Key(), rival.Name(), rival.DefaultBranch(), rival.Pattern(), rival.Languages(), rival.GatePolicy(), rival.GateDecided(), rival.FormerDefaultBranches(), rival.Version()+1)
		require.NoError(t, err)
		return next
	}
}

func gateOf(t *testing.T, maxErrors int) gatepolicy.Policy {
	t.Helper()
	rule, err := gatepolicy.NewRule("code_quality", gatepolicy.StrategyCountBySeverity, gatepolicy.WithThreshold("maxError", float64(maxErrors)), gatepolicy.WithThreshold("maxWarning", 0), gatepolicy.WithThreshold("maxNote", 0))
	require.NoError(t, err)
	policy, err := gatepolicy.NewPolicy([]gatepolicy.Rule{rule})
	require.NoError(t, err)
	return policy
}

func enforceGate(t *testing.T, maxErrors int) reviseproject.Change {
	t.Helper()
	gate := gateOf(t, maxErrors)
	return func(project *projectagg.Project, now time.Time) (bool, error) {
		return project.EnforceGate(gate, now)
	}
}

func TestReviseRefusesToWriteOverAnotherGateThatWasSetMeanwhile(t *testing.T) {
	repo := seeded(t)
	repo.beforeSave = func(attempt int, stored projectagg.Project) projectagg.Project {
		if attempt == 1 {
			return rivalEnforcesAnotherGate(t, 2)(attempt, stored)
		}
		return stored
	}
	reviser := reviseproject.NewReviser(repo)

	revision, err := reviser.Revise(context.Background(), testTenant, reviseproject.ByID(repo.stored.ID()), projectagg.PartQualityGate, enforceGate(t, 1))

	require.ErrorIs(t, err, projectagg.ErrPartChangedMeanwhile)
	assert.Empty(t, revision.Events)
	assert.True(t, repo.stored.GatePolicy().Equal(gateOf(t, 2)), "what the other request stored stays")
	assert.Equal(t, 1, repo.saves, "it is not tried again over the other gate")
}

func TestReviseIsNotAConflictWhenTheOtherRequestLeftWhatThisOneAsks(t *testing.T) {
	repo := seeded(t)
	repo.beforeSave = func(attempt int, stored projectagg.Project) projectagg.Project {
		if attempt == 1 {
			return rivalEnforcesAnotherGate(t, 1)(attempt, stored)
		}
		return stored
	}
	reviser := reviseproject.NewReviser(repo)

	revision, err := reviser.Revise(context.Background(), testTenant, reviseproject.ByID(repo.stored.ID()), projectagg.PartQualityGate, enforceGate(t, 1))

	require.NoError(t, err)
	assert.Empty(t, revision.Events, "the other request already said it")
	assert.Equal(t, 1, repo.saves)
}

func TestReviseKeepsAChangeOfAnotherPartWhenThePartItReplacesIsAsItWas(t *testing.T) {
	repo := seeded(t)
	repo.beforeSave = func(attempt int, stored projectagg.Project) projectagg.Project {
		if attempt == 1 {
			return rivalAdoptsGo(t)(attempt, stored)
		}
		return stored
	}
	reviser := reviseproject.NewReviser(repo)

	_, err := reviser.Revise(context.Background(), testTenant, reviseproject.ByID(repo.stored.ID()), projectagg.PartQualityGate, enforceGate(t, 1))

	require.NoError(t, err)
	assert.True(t, repo.stored.GatePolicy().Equal(gateOf(t, 1)))
	assert.Len(t, repo.stored.Languages(), 1)
}
