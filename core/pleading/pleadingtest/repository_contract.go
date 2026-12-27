package pleadingtest

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	pleadingagg "github.com/usegavel/gavel/core/pleading/domain/aggregates"
	"github.com/usegavel/gavel/core/pleading/domain/repositories"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

const (
	parallelFilings = 20
	numFractional   = 7
	numShared       = 5
	numAmended      = 3
	numRacing       = 9
)

type RepositorySubject struct {
	Repository   repositories.PleadingRepository
	TenantID     tenant.TenantID
	NewProjectID func() projectvo.ProjectID
}

func RunRepositoryContract(t *testing.T, newSubject func(t *testing.T) RepositorySubject) {
	t.Helper()

	t.Run("a saved pleading is found by its number with the id and the fraction of second it was saved with", func(t *testing.T) {
		subject := newSubject(t)
		projectID := subject.NewProjectID()
		filedAt := time.Date(2026, 5, 21, 12, 0, 0, 123456000, time.UTC)
		plea, err := pleadingagg.FilePleading(subject.TenantID, projectID, Number(t, numFractional),
			Proposal(t, "Add login", "alice", "feature", "main"), RunSeen(t, "abc", "feature", filedAt.Add(-time.Hour), filedAt), filedAt)
		require.NoError(t, err)
		require.NoError(t, subject.Repository.Save(t.Context(), plea))

		found, err := subject.Repository.FindByNumber(t.Context(), subject.TenantID, projectID, Number(t, numFractional))

		require.NoError(t, err)
		assert.True(t, plea.ID().Equal(found.ID()))
		assert.Equal(t, 1, found.Version())
		assert.True(t, found.Proposal().Equal(plea.Proposal()))
		assert.True(t, found.Run().Equal(plea.Run()))
		assert.True(t, filedAt.Equal(found.FiledAt()), "filed at %s, found %s", filedAt, found.FiledAt())
		assert.True(t, filedAt.Equal(found.AmendedAt()))
		assert.Empty(t, found.Events())
	})

	t.Run("a second pleading with the number of another is refused instead of replacing it", func(t *testing.T) {
		subject := newSubject(t)
		projectID := subject.NewProjectID()
		first := Filed(t, subject.TenantID, projectID, 1, "first")
		second := Filed(t, subject.TenantID, projectID, 1, "second")
		require.NoError(t, subject.Repository.Save(t.Context(), first))

		err := subject.Repository.Save(t.Context(), second)

		require.ErrorIs(t, err, pleadingagg.ErrNumberTaken)
		found, err := subject.Repository.FindByNumber(t.Context(), subject.TenantID, projectID, Number(t, 1))
		require.NoError(t, err)
		assert.True(t, first.ID().Equal(found.ID()))
		assert.Equal(t, "first", found.Proposal().Title().String())
	})

	t.Run("the same number in two projects are two pleadings", func(t *testing.T) {
		subject := newSubject(t)
		one, other := subject.NewProjectID(), subject.NewProjectID()
		require.NoError(t, subject.Repository.Save(t.Context(), Filed(t, subject.TenantID, one, numShared, "in one")))
		require.NoError(t, subject.Repository.Save(t.Context(), Filed(t, subject.TenantID, other, numShared, "in other")))

		foundOne, err := subject.Repository.FindByNumber(t.Context(), subject.TenantID, one, Number(t, numShared))
		require.NoError(t, err)
		foundOther, err := subject.Repository.FindByNumber(t.Context(), subject.TenantID, other, Number(t, numShared))
		require.NoError(t, err)
		assert.Equal(t, "in one", foundOne.Proposal().Title().String())
		assert.Equal(t, "in other", foundOther.Proposal().Title().String())
	})

	t.Run("an amended pleading keeps its id and moves to the next version", func(t *testing.T) {
		subject := newSubject(t)
		projectID := subject.NewProjectID()
		require.NoError(t, subject.Repository.Save(t.Context(), Filed(t, subject.TenantID, projectID, numAmended, "first")))
		loaded, err := subject.Repository.FindByNumber(t.Context(), subject.TenantID, projectID, Number(t, numAmended))
		require.NoError(t, err)
		later := Moment.Add(time.Hour + 654321*time.Microsecond)

		changed, err := loaded.Amend(Proposal(t, "second", "bob", "feature", "main"), Run(t, "def", "feature", Moment.Add(time.Minute)), later)
		require.NoError(t, err)
		require.True(t, changed)
		require.NoError(t, subject.Repository.Save(t.Context(), loaded))

		found, err := subject.Repository.FindByNumber(t.Context(), subject.TenantID, projectID, Number(t, numAmended))
		require.NoError(t, err)
		assert.True(t, loaded.ID().Equal(found.ID()))
		assert.Equal(t, 2, found.Version())
		assert.Equal(t, "second", found.Proposal().Title().String())
		assert.Equal(t, "def", found.Run().Commit().String())
		assert.True(t, later.Equal(found.AmendedAt()))
		assert.True(t, Moment.Equal(found.FiledAt()))
	})

	t.Run("saving from a version that is no longer the stored one is refused", func(t *testing.T) {
		subject := newSubject(t)
		projectID := subject.NewProjectID()
		require.NoError(t, subject.Repository.Save(t.Context(), Filed(t, subject.TenantID, projectID, numAmended, "first")))
		slow, err := subject.Repository.FindByNumber(t.Context(), subject.TenantID, projectID, Number(t, numAmended))
		require.NoError(t, err)
		fast, err := subject.Repository.FindByNumber(t.Context(), subject.TenantID, projectID, Number(t, numAmended))
		require.NoError(t, err)
		_, err = fast.Amend(Proposal(t, "fast", "alice", "feature", "main"), Run(t, "fast", "feature", Moment.Add(time.Minute)), Moment.Add(time.Hour))
		require.NoError(t, err)
		require.NoError(t, subject.Repository.Save(t.Context(), fast))
		_, err = slow.Amend(Proposal(t, "slow", "alice", "feature", "main"), Run(t, "slow", "feature", Moment.Add(time.Minute)), Moment.Add(time.Hour))
		require.NoError(t, err)

		err = subject.Repository.Save(t.Context(), slow)

		require.ErrorIs(t, err, pleadingagg.ErrConcurrentUpdate)
		found, err := subject.Repository.FindByNumber(t.Context(), subject.TenantID, projectID, Number(t, numAmended))
		require.NoError(t, err)
		assert.Equal(t, "fast", found.Proposal().Title().String())
	})

	t.Run("a number that was never filed is not found, and neither is it for another tenant", func(t *testing.T) {
		subject := newSubject(t)
		projectID := subject.NewProjectID()
		require.NoError(t, subject.Repository.Save(t.Context(), Filed(t, subject.TenantID, projectID, 1, "mine")))

		_, err := subject.Repository.FindByNumber(t.Context(), subject.TenantID, projectID, Number(t, 2))
		require.ErrorIs(t, err, pleadingagg.ErrPleadingNotFound)
		_, err = subject.Repository.FindByNumber(t.Context(), tenant.NewTenantID(uuid.New()), projectID, Number(t, 1))
		require.ErrorIs(t, err, pleadingagg.ErrPleadingNotFound)
	})

	t.Run("of many filed at once with the same number exactly one is stored", func(t *testing.T) {
		subject := newSubject(t)
		projectID := subject.NewProjectID()
		var stored, taken atomic.Int32
		var group sync.WaitGroup
		for index := 0; index < parallelFilings; index++ {
			racing := Filed(t, subject.TenantID, projectID, numRacing, "racing")
			group.Add(1)
			go func() {
				defer group.Done()
				err := subject.Repository.Save(t.Context(), racing)
				switch {
				case err == nil:
					stored.Add(1)
				case assert.ErrorIs(t, err, pleadingagg.ErrNumberTaken):
					taken.Add(1)
				}
			}()
		}
		group.Wait()

		assert.Equal(t, int32(1), stored.Load())
		assert.Equal(t, int32(parallelFilings-1), taken.Load())
	})
}
