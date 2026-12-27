package memory_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/offer"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var (
	otherTenantID   = tenant.NewTenantID(uuid.MustParse("44444444-4444-4444-4444-444444444444"))
	baselineProject = projectvo.NewProjectID(uuid.MustParse("33333333-3333-3333-3333-333333333333"))
)

func baselineBranch(t *testing.T, name string) casefilevo.Branch {
	t.Helper()
	branch, err := casefilevo.NewBranch(name)
	require.NoError(t, err)
	return branch
}

func seedOf(t *testing.T, branch string, fingerprints ...string) baseline.Baseline {
	t.Helper()
	seeded, err := baseline.Seed(testTenantID, baselineProject, baselineBranch(t, branch), standing.New(casefiletest.KnownFindings(fingerprints), standing.UnknownViolations(), standing.Unmeasured()))
	require.NoError(t, err)
	return seeded
}

func TestBaselineRepositoryFindsWhatWasSeeded(t *testing.T) {
	repo := memory.NewBaselineRepository()
	ctx := context.Background()
	require.NoError(t, repo.Save(ctx, seedOf(t, "main", "fp-1")))

	found, err := repo.FindByBranch(ctx, testTenantID, baselineProject, baselineBranch(t, "main"))

	require.NoError(t, err)
	assert.Equal(t, []string{"fp-1"}, found.Standing().Fingerprints())
	assert.Equal(t, 1, found.Version())
	assert.Equal(t, "main", found.Branch().String())
	assert.Equal(t, testTenantID, found.TenantID())
	assert.Equal(t, baselineProject, found.ProjectID())
}

func TestBaselineRepositoryFindsNothingForAnUnknownBranch(t *testing.T) {
	repo := memory.NewBaselineRepository()

	_, err := repo.FindByBranch(context.Background(), testTenantID, baselineProject, baselineBranch(t, "main"))

	require.ErrorIs(t, err, baseline.ErrBaselineNotFound)
}

func TestBaselineRepositoryIsScopedByTenant(t *testing.T) {
	repo := memory.NewBaselineRepository()
	ctx := context.Background()
	require.NoError(t, repo.Save(ctx, seedOf(t, "main", "fp-1")))

	_, err := repo.FindByBranch(ctx, otherTenantID, baselineProject, baselineBranch(t, "main"))

	require.ErrorIs(t, err, baseline.ErrBaselineNotFound)
}

func TestBaselineRepositoryKeepsBranchesApart(t *testing.T) {
	repo := memory.NewBaselineRepository()
	ctx := context.Background()
	require.NoError(t, repo.Save(ctx, seedOf(t, "main", "on-main")))
	require.NoError(t, repo.Save(ctx, seedOf(t, "feature", "on-feature")))

	main, err := repo.FindByBranch(ctx, testTenantID, baselineProject, baselineBranch(t, "main"))
	require.NoError(t, err)
	feature, err := repo.FindByBranch(ctx, testTenantID, baselineProject, baselineBranch(t, "feature"))
	require.NoError(t, err)

	assert.Equal(t, []string{"on-main"}, main.Standing().Fingerprints())
	assert.Equal(t, []string{"on-feature"}, feature.Standing().Fingerprints())
}

func TestBaselineRepositorySeedingAnExistingBranchConflicts(t *testing.T) {
	repo := memory.NewBaselineRepository()
	ctx := context.Background()
	require.NoError(t, repo.Save(ctx, seedOf(t, "main", "fp-1")))

	err := repo.Save(ctx, seedOf(t, "main", "fp-2"))

	require.ErrorIs(t, err, baseline.ErrConcurrentUpdate)
	found, findErr := repo.FindByBranch(ctx, testTenantID, baselineProject, baselineBranch(t, "main"))
	require.NoError(t, findErr)
	assert.Equal(t, []string{"fp-1"}, found.Standing().Fingerprints())
}

func TestBaselineRepositoryUpdateBumpsTheVersion(t *testing.T) {
	repo := memory.NewBaselineRepository()
	ctx := context.Background()
	require.NoError(t, repo.Save(ctx, seedOf(t, "main", "fp-1")))
	loaded, err := repo.FindByBranch(ctx, testTenantID, baselineProject, baselineBranch(t, "main"))
	require.NoError(t, err)

	loaded.ApplyVerdict(offer.Of(casefiletest.PassingVerdict(t), standing.New(casefiletest.KnownFindings([]string{"fp-2"}), standing.UnknownViolations(), standing.Unmeasured()), time.Time{}))
	require.NoError(t, repo.Save(ctx, loaded))

	reloaded, err := repo.FindByBranch(ctx, testTenantID, baselineProject, baselineBranch(t, "main"))
	require.NoError(t, err)
	assert.Equal(t, []string{"fp-2"}, reloaded.Standing().Fingerprints())
	assert.Equal(t, 2, reloaded.Version())
}

func TestBaselineRepositoryRejectsAnUpdateFromAStaleCopy(t *testing.T) {
	repo := memory.NewBaselineRepository()
	ctx := context.Background()
	require.NoError(t, repo.Save(ctx, seedOf(t, "main", "fp-1")))
	first, err := repo.FindByBranch(ctx, testTenantID, baselineProject, baselineBranch(t, "main"))
	require.NoError(t, err)
	second, err := repo.FindByBranch(ctx, testTenantID, baselineProject, baselineBranch(t, "main"))
	require.NoError(t, err)

	first.ApplyVerdict(offer.Of(casefiletest.PassingVerdict(t), standing.New(casefiletest.KnownFindings([]string{"from-first"}), standing.UnknownViolations(), standing.Unmeasured()), time.Time{}))
	second.ApplyVerdict(offer.Of(casefiletest.PassingVerdict(t), standing.New(casefiletest.KnownFindings([]string{"from-second"}), standing.UnknownViolations(), standing.Unmeasured()), time.Time{}))
	require.NoError(t, repo.Save(ctx, first))
	err = repo.Save(ctx, second)

	require.ErrorIs(t, err, baseline.ErrConcurrentUpdate)
	reloaded, findErr := repo.FindByBranch(ctx, testTenantID, baselineProject, baselineBranch(t, "main"))
	require.NoError(t, findErr)
	assert.Equal(t, []string{"from-first"}, reloaded.Standing().Fingerprints())
}

func TestBaselineRepositoryRejectsAnUpdateOfAMissingBaseline(t *testing.T) {
	repo := memory.NewBaselineRepository()
	stored, err := baseline.Reconstitute(testTenantID, baselineProject, baselineBranch(t, "main"), standing.Standing{}, time.Time{}, 3)
	require.NoError(t, err)

	err = repo.Save(context.Background(), stored)

	require.ErrorIs(t, err, baseline.ErrConcurrentUpdate)
}

func TestBaselineRepositoryContract(t *testing.T) {
	casefiletest.VerifyBaselineRepositoryContract(t, func(t *testing.T) casefiletest.BaselineSubject {
		t.Helper()
		return casefiletest.BaselineSubject{Repository: memory.NewBaselineRepository(), TenantID: testTenantID, ProjectID: baselineProject, Branch: "main"}
	})
}

func TestBaselineRepositoryKeepsFindingsBySubtype(t *testing.T) {
	casefiletest.VerifyBaselineFindingsBySubtype(t, func(t *testing.T) casefiletest.BaselineSubject {
		t.Helper()
		return casefiletest.BaselineSubject{Repository: memory.NewBaselineRepository(), TenantID: testTenantID, ProjectID: baselineProject, Branch: "main"}
	})
}

func TestStageStoresWhatItReceivesWhenTheRepositoryHoldsNothing(t *testing.T) {
	repo := memory.NewBaselineRepository()
	ctx := context.Background()

	require.NoError(t, repo.Stage(ctx, seedOf(t, "main", "fp-server")))

	found, err := repo.FindByBranch(ctx, testTenantID, baselineProject, baselineBranch(t, "main"))
	require.NoError(t, err)
	assert.Equal(t, []string{"fp-server"}, found.Standing().Fingerprints())
}

func TestStageReplacesALoadedBaselineWhateverItsVersion(t *testing.T) {
	repo := memory.NewBaselineRepository()
	ctx := context.Background()
	require.NoError(t, repo.Save(ctx, seedOf(t, "main", "fp-local")))
	loaded, err := repo.FindByBranch(ctx, testTenantID, baselineProject, baselineBranch(t, "main"))
	require.NoError(t, err)
	require.Equal(t, 1, loaded.Version())

	require.NoError(t, repo.Stage(ctx, seedOf(t, "main", "fp-server")))

	found, err := repo.FindByBranch(ctx, testTenantID, baselineProject, baselineBranch(t, "main"))
	require.NoError(t, err)
	assert.Equal(t, []string{"fp-server"}, found.Standing().Fingerprints())
	assert.Equal(t, 2, found.Version())
}

func TestStageTwiceInARowKeepsTheLast(t *testing.T) {
	repo := memory.NewBaselineRepository()
	ctx := context.Background()

	require.NoError(t, repo.Stage(ctx, seedOf(t, "main", "first")))
	require.NoError(t, repo.Stage(ctx, seedOf(t, "main", "second")))

	found, err := repo.FindByBranch(ctx, testTenantID, baselineProject, baselineBranch(t, "main"))
	require.NoError(t, err)
	assert.Equal(t, []string{"second"}, found.Standing().Fingerprints())
}

func TestSavingACopyLoadedBeforeAStageIsStillRefused(t *testing.T) {
	repo := memory.NewBaselineRepository()
	ctx := context.Background()
	require.NoError(t, repo.Save(ctx, seedOf(t, "main", "fp-local")))
	loaded, err := repo.FindByBranch(ctx, testTenantID, baselineProject, baselineBranch(t, "main"))
	require.NoError(t, err)
	require.NoError(t, repo.Stage(ctx, seedOf(t, "main", "fp-server")))

	err = repo.Save(ctx, loaded)

	require.ErrorIs(t, err, baseline.ErrConcurrentUpdate)
	current, err := repo.FindByBranch(ctx, testTenantID, baselineProject, baselineBranch(t, "main"))
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, current))
}
