package organizationtest

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	useragg "github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	"github.com/usegavel/gavel/core/organization/domain/repositories"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

var contractMoment = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

type UserRepositorySubject struct {
	Repository repositories.UserRepository
	TenantID   tenantvo.TenantID
}

func RunUserRepositoryContract(t *testing.T, newSubject func(t *testing.T) UserRepositorySubject) {
	t.Helper()

	t.Run("a second user with the email of another in the same organization is refused", func(t *testing.T) {
		subject := newSubject(t)
		saved := contractUser(t, subject.TenantID, "alice@example.com")
		require.NoError(t, subject.Repository.Save(t.Context(), saved))

		err := subject.Repository.Save(t.Context(), contractUser(t, subject.TenantID, "alice@example.com"))

		require.ErrorIs(t, err, useragg.ErrEmailAlreadyInUse)
	})

	t.Run("a new user with the id of a stored one is a concurrent update", func(t *testing.T) {
		subject := newSubject(t)
		saved := contractUser(t, subject.TenantID, "alice@example.com")
		require.NoError(t, subject.Repository.Save(t.Context(), saved))

		err := subject.Repository.Save(t.Context(), saved)

		require.ErrorIs(t, err, useragg.ErrConcurrentUpdate)
	})

	t.Run("a stale user is a concurrent update, even when it takes an email that is not its own", func(t *testing.T) {
		subject := newSubject(t)
		alice := contractUser(t, subject.TenantID, "alice@example.com")
		require.NoError(t, subject.Repository.Save(t.Context(), alice))
		require.NoError(t, subject.Repository.Save(t.Context(), contractUser(t, subject.TenantID, "bob@example.com")))
		stale, err := subject.Repository.ByID(t.Context(), alice.ID())
		require.NoError(t, err)
		current, err := subject.Repository.ByID(t.Context(), alice.ID())
		require.NoError(t, err)
		require.NoError(t, current.ChangeEmail(contractEmail(t, "alice.new@example.com"), contractMoment.Add(time.Hour)))
		require.NoError(t, subject.Repository.Save(t.Context(), current))
		require.NoError(t, stale.ChangeEmail(contractEmail(t, "bob@example.com"), contractMoment.Add(2*time.Hour)))

		err = subject.Repository.Save(t.Context(), stale)

		require.ErrorIs(t, err, useragg.ErrConcurrentUpdate)
		assert.NotErrorIs(t, err, useragg.ErrEmailAlreadyInUse)
	})

	t.Run("an up to date user that takes the email of another is refused", func(t *testing.T) {
		subject := newSubject(t)
		alice := contractUser(t, subject.TenantID, "alice@example.com")
		require.NoError(t, subject.Repository.Save(t.Context(), alice))
		require.NoError(t, subject.Repository.Save(t.Context(), contractUser(t, subject.TenantID, "bob@example.com")))
		stored, err := subject.Repository.ByID(t.Context(), alice.ID())
		require.NoError(t, err)
		require.NoError(t, stored.ChangeEmail(contractEmail(t, "bob@example.com"), contractMoment.Add(time.Hour)))

		err = subject.Repository.Save(t.Context(), stored)

		require.ErrorIs(t, err, useragg.ErrEmailAlreadyInUse)
	})
}

func contractEmail(tb testing.TB, raw string) uservo.Email {
	tb.Helper()
	return UserEmail(tb, raw)
}

func contractUser(tb testing.TB, tenantID tenantvo.TenantID, raw string) useragg.User {
	tb.Helper()
	created, err := useragg.NewUser(tenantID, contractEmail(tb, raw), UserDisplayName(tb, "Alice"), uservo.RoleAdmin, contractMoment)
	require.NoError(tb, err)
	created.ClearEvents()
	return created
}
