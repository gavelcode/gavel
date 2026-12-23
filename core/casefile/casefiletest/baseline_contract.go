package casefiletest

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	"github.com/usegavel/gavel/core/casefile/domain/repositories"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type BaselineSubject struct {
	Repository repositories.BaselineRepository
	TenantID   tenant.TenantID
	ProjectID  projectvo.ProjectID
	Branch     string
}

func VerifyBaselineRepositoryContract(t *testing.T, newSubject func(t *testing.T) BaselineSubject) {
	t.Helper()

	t.Run("a baseline with no violations is known to have none", func(t *testing.T) {
		subject := newSubject(t)
		SeedBaseline(t, subject.Repository, subject.TenantID, subject.ProjectID, subject.Branch,
			standing.New(standing.KnownFindings(nil), standing.KnownViolations(nil), standing.Unmeasured()))

		found := LoadBaseline(t, subject.Repository, subject.TenantID, subject.ProjectID, subject.Branch)

		assert.True(t, found.Standing().Violations().IsKnown())
		assert.Empty(t, found.Standing().ViolationIDs())
	})

	t.Run("a baseline that never measured the violations does not know them", func(t *testing.T) {
		subject := newSubject(t)
		SeedBaseline(t, subject.Repository, subject.TenantID, subject.ProjectID, subject.Branch,
			standing.New(standing.KnownFindings([]string{"fp1"}), standing.UnknownViolations(), standing.Unmeasured()))

		found := LoadBaseline(t, subject.Repository, subject.TenantID, subject.ProjectID, subject.Branch)

		assert.False(t, found.Standing().Violations().IsKnown())
		assert.Equal(t, []string{"fp1"}, found.Standing().Fingerprints())
	})

	t.Run("a baseline with no findings is known to have none", func(t *testing.T) {
		subject := newSubject(t)
		SeedBaseline(t, subject.Repository, subject.TenantID, subject.ProjectID, subject.Branch,
			standing.New(standing.KnownFindings(nil), standing.KnownViolations([]string{"v"}), standing.Unmeasured()))

		found := LoadBaseline(t, subject.Repository, subject.TenantID, subject.ProjectID, subject.Branch)

		assert.True(t, found.Standing().Findings().IsKnown())
		assert.Empty(t, found.Standing().Fingerprints())
	})

	t.Run("a baseline that never observed the findings does not know them", func(t *testing.T) {
		subject := newSubject(t)
		SeedBaseline(t, subject.Repository, subject.TenantID, subject.ProjectID, subject.Branch,
			standing.New(standing.UnknownFindings(), standing.KnownViolations([]string{"v"}), standing.Unmeasured()))

		found := LoadBaseline(t, subject.Repository, subject.TenantID, subject.ProjectID, subject.Branch)

		assert.False(t, found.Standing().Findings().IsKnown())
	})

	t.Run("a baseline remembers the start of the run it stands for", func(t *testing.T) {
		subject := newSubject(t)
		started := time.Date(2025, 6, 1, 10, 0, 0, 0, time.UTC)
		seeded, err := baseline.SeedFromRun(subject.TenantID, subject.ProjectID, Branch(t, subject.Branch), Standing([]string{"x"}, nil), started)
		require.NoError(t, err)
		require.NoError(t, subject.Repository.Save(t.Context(), seeded))

		found := LoadBaseline(t, subject.Repository, subject.TenantID, subject.ProjectID, subject.Branch)

		assert.True(t, started.Equal(found.StandsFor()))
	})

	t.Run("a baseline that stands for no run has no time", func(t *testing.T) {
		subject := newSubject(t)
		SeedBaseline(t, subject.Repository, subject.TenantID, subject.ProjectID, subject.Branch, Standing([]string{"x"}, nil))

		found := LoadBaseline(t, subject.Repository, subject.TenantID, subject.ProjectID, subject.Branch)

		assert.True(t, found.StandsFor().IsZero())
	})

	t.Run("a run that started before the stored one cannot move the baseline back", func(t *testing.T) {
		subject := newSubject(t)
		started := time.Date(2025, 6, 1, 10, 0, 0, 0, time.UTC)
		SeedBaseline(t, subject.Repository, subject.TenantID, subject.ProjectID, subject.Branch, Standing([]string{"x"}, nil))
		later := LoadBaseline(t, subject.Repository, subject.TenantID, subject.ProjectID, subject.Branch)
		later.ApplyVerdict(passingVerdict(t), Standing([]string{}, nil), started.Add(time.Hour))
		require.NoError(t, subject.Repository.Save(t.Context(), later))

		earlier := LoadBaseline(t, subject.Repository, subject.TenantID, subject.ProjectID, subject.Branch)
		earlier.ApplyVerdict(passingVerdict(t), Standing([]string{"x"}, nil), started)

		assert.Empty(t, earlier.Standing().Fingerprints())
	})

	t.Run("a baseline that was never stored is not found", func(t *testing.T) {
		subject := newSubject(t)

		assert.False(t, HasBaseline(t, subject.Repository, subject.TenantID, subject.ProjectID, subject.Branch))
	})
}

func passingVerdict(t *testing.T) verdict.Result {
	t.Helper()
	result, err := verdict.ReconstituteResult("pass", nil, time.Date(2025, 6, 15, 10, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	return result
}
