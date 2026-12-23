package casefiletest

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/domain/repositories"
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

	t.Run("a baseline that was never stored is not found", func(t *testing.T) {
		subject := newSubject(t)

		assert.False(t, HasBaseline(t, subject.Repository, subject.TenantID, subject.ProjectID, subject.Branch))
	})
}
