package casefiletest

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	"github.com/usegavel/gavel/core/casefile/domain/repositories"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/offer"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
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
			standing.New(KnownFindings(nil), standing.KnownViolations(nil), standing.Unmeasured()))

		found := LoadBaseline(t, subject.Repository, subject.TenantID, subject.ProjectID, subject.Branch)

		assert.True(t, found.Standing().Violations().IsKnown())
		assert.Empty(t, found.Standing().ViolationIDs())
	})

	t.Run("a baseline that never measured the violations does not know them", func(t *testing.T) {
		subject := newSubject(t)
		SeedBaseline(t, subject.Repository, subject.TenantID, subject.ProjectID, subject.Branch,
			standing.New(KnownFindings([]string{"fp1"}), standing.UnknownViolations(), standing.Unmeasured()))

		found := LoadBaseline(t, subject.Repository, subject.TenantID, subject.ProjectID, subject.Branch)

		assert.False(t, found.Standing().Violations().IsKnown())
		assert.Equal(t, []string{"fp1"}, found.Standing().Fingerprints())
	})

	t.Run("a baseline keeps where each finding and violation was seen", func(t *testing.T) {
		subject := newSubject(t)
		tool := Source(t, "eslint")
		checker := Source(t, "archtest")
		stood := standing.New(
			KnownFindings([]string{"fp1", "fp2", "fp3"}).WithOrigins(map[string]standing.Origin{
				"fp1": standing.NewOrigin(tool, "frontend/app.ts"),
				"fp2": standing.NewOrigin(evidence.Source{}, "backend/main.go"),
			}),
			standing.KnownViolations([]string{"v1", "v2"}).WithOrigins(map[string]standing.Origin{
				"v1": standing.NewOrigin(checker, "frontend/src"),
			}),
			standing.Unmeasured())
		SeedBaseline(t, subject.Repository, subject.TenantID, subject.ProjectID, subject.Branch, stood)

		found := LoadBaseline(t, subject.Repository, subject.TenantID, subject.ProjectID, subject.Branch)

		assert.Equal(t, stood.Findings().Origins(), found.Standing().Findings().Origins())
		assert.Equal(t, stood.Violations().Origins(), found.Standing().Violations().Origins())
		assert.ElementsMatch(t, []string{"fp1", "fp2", "fp3"}, found.Standing().Fingerprints())
	})

	t.Run("a baseline with no findings is known to have none", func(t *testing.T) {
		subject := newSubject(t)
		SeedBaseline(t, subject.Repository, subject.TenantID, subject.ProjectID, subject.Branch,
			standing.New(KnownFindings(nil), standing.KnownViolations([]string{"v"}), standing.Unmeasured()))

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
		later.ApplyVerdict(offer.Of(PassingVerdict(t), Standing([]string{}, nil), started.Add(time.Hour)))
		require.NoError(t, subject.Repository.Save(t.Context(), later))

		earlier := LoadBaseline(t, subject.Repository, subject.TenantID, subject.ProjectID, subject.Branch)
		earlier.ApplyVerdict(offer.Of(PassingVerdict(t), Standing([]string{"x"}, nil), started))

		assert.Empty(t, earlier.Standing().Fingerprints())
	})

	t.Run("a baseline that was never stored is not found", func(t *testing.T) {
		subject := newSubject(t)

		assert.False(t, HasBaseline(t, subject.Repository, subject.TenantID, subject.ProjectID, subject.Branch))
	})
}

func VerifyBaselineFindingsBySubtype(t *testing.T, newSubject func(t *testing.T) BaselineSubject) {
	t.Helper()

	t.Run("a baseline keeps each fingerprint under its subtype", func(t *testing.T) {
		subject := newSubject(t)
		filed := map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1", "q2"}, evidence.SubtypeSAST: {"s1"}}
		SeedBaseline(t, subject.Repository, subject.TenantID, subject.ProjectID, subject.Branch,
			standing.New(FindingsOf(filed), standing.UnknownViolations(), standing.Unmeasured()))

		found := LoadBaseline(t, subject.Repository, subject.TenantID, subject.ProjectID, subject.Branch)

		assert.Equal(t, filed, found.Standing().Findings().BySubtype())
	})

	t.Run("a subtype analysed without findings stays known and one never analysed stays unknown", func(t *testing.T) {
		subject := newSubject(t)
		SeedBaseline(t, subject.Repository, subject.TenantID, subject.ProjectID, subject.Branch,
			standing.New(FindingsOf(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: nil}), standing.UnknownViolations(), standing.Unmeasured()))

		found := LoadBaseline(t, subject.Repository, subject.TenantID, subject.ProjectID, subject.Branch)

		assert.True(t, found.Standing().Findings().Knows(evidence.SubtypeSAST))
		assert.Empty(t, found.Standing().Findings().BySubtype()[evidence.SubtypeSAST])
		assert.False(t, found.Standing().Findings().Knows(evidence.SubtypeSecrets))
	})

	for _, outcome := range []string{"pass", "fail"} {
		t.Run("a "+outcome+"ing run that submits one subtype without findings clears only that subtype once stored", func(t *testing.T) {
			subject := newSubject(t)
			SeedBaseline(t, subject.Repository, subject.TenantID, subject.ProjectID, subject.Branch,
				standing.New(FindingsOf(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: {"s1"}}), standing.UnknownViolations(), standing.Unmeasured()))
			stored := LoadBaseline(t, subject.Repository, subject.TenantID, subject.ProjectID, subject.Branch)
			stored.ApplyVerdict(offer.Of(outcomeVerdict(t, outcome), standing.New(FindingsOf(map[evidence.Subtype][]string{evidence.SubtypeSAST: nil}), standing.UnknownViolations(), standing.Unmeasured()), time.Time{}))
			require.NoError(t, subject.Repository.Save(t.Context(), stored))

			found := LoadBaseline(t, subject.Repository, subject.TenantID, subject.ProjectID, subject.Branch)

			assert.Equal(t, map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: nil}, found.Standing().Findings().BySubtype())
			assert.True(t, found.Standing().Findings().Knows(evidence.SubtypeSAST))
		})
	}

	t.Run("a run of one subtype keeps the others of the stored baseline", func(t *testing.T) {
		subject := newSubject(t)
		SeedBaseline(t, subject.Repository, subject.TenantID, subject.ProjectID, subject.Branch,
			standing.New(FindingsOf(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: {"s1"}}), standing.UnknownViolations(), standing.Unmeasured()))
		stored := LoadBaseline(t, subject.Repository, subject.TenantID, subject.ProjectID, subject.Branch)
		stored.ApplyVerdict(offer.Of(PassingVerdict(t), standing.New(FindingsOf(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q2"}}), standing.UnknownViolations(), standing.Unmeasured()), time.Time{}))
		require.NoError(t, subject.Repository.Save(t.Context(), stored))

		found := LoadBaseline(t, subject.Repository, subject.TenantID, subject.ProjectID, subject.Branch)

		assert.Equal(t, map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q2"}, evidence.SubtypeSAST: {"s1"}}, found.Standing().Findings().BySubtype())
	})
}

func outcomeVerdict(t *testing.T, outcome string) verdict.Result {
	t.Helper()
	result, err := verdict.ReconstituteResult(outcome, nil, time.Date(2025, 6, 15, 10, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	return result
}

func PassingVerdict(t *testing.T) verdict.Result {
	t.Helper()
	rulings := []verdict.Ruling{verdict.NewRuling(evidence.SubtypeCodeQuality, true, ""), verdict.NewRuling(evidence.SubtypeArchitecture, true, "")}
	result, err := verdict.ReconstituteResult("pass", rulings, time.Date(2025, 6, 15, 10, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	return result
}
