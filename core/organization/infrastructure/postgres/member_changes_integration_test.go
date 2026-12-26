package postgres_test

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

	useragg "github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	pgorg "github.com/usegavel/gavel/core/organization/infrastructure/postgres"
	"github.com/usegavel/gavel/core/organization/organizationtest"
)

func TestChangeMemberGivesTheMemberAndHowManyActiveAdministratorsRemain(t *testing.T) {
	database := setupDB(t)
	repo := pgorg.NewUserRepo(database)
	tenant := seedTenant(t, database, "acme")
	someone := seedUser(t, database, tenant.ID(), "a@example.com")
	seedUser(t, database, tenant.ID(), "b@example.com")
	gone := seedUser(t, database, tenant.ID(), "gone@example.com")
	elsewhere := seedTenant(t, database, "elsewhere")
	seedUser(t, database, elsewhere.ID(), "z@example.com")
	stored, err := repo.ByID(context.Background(), gone.ID())
	require.NoError(t, err)
	require.NoError(t, stored.Deactivate(organizationtest.OtherAdministrators(t, 1), testTime))
	stored.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), stored))

	var seen uservo.OtherAdministrators
	err = repo.ChangeMember(context.Background(), tenant.ID(), someone.ID(), func(member *useragg.User, others uservo.OtherAdministrators) error {
		assert.True(t, member.ID().Equal(someone.ID()))
		seen = others
		return nil
	})

	require.NoError(t, err)
	assert.Equal(t, 1, seen.Count())
}

func TestChangeMemberSavesWhatTheFunctionChanged(t *testing.T) {
	database := setupDB(t)
	repo := pgorg.NewUserRepo(database)
	tenant := seedTenant(t, database, "acme")
	seedUser(t, database, tenant.ID(), "keeps@example.com")
	member := seedUser(t, database, tenant.ID(), "a@example.com")

	err := repo.ChangeMember(context.Background(), tenant.ID(), member.ID(), func(found *useragg.User, others uservo.OtherAdministrators) error {
		return found.ChangeRole(uservo.RoleMaintainer, others, testTime.Add(time.Hour))
	})

	require.NoError(t, err)
	got, err := repo.ByID(context.Background(), member.ID())
	require.NoError(t, err)
	assert.True(t, got.Role().Equal(uservo.RoleMaintainer))
	assert.Equal(t, 2, got.Version())
}

func TestChangeMemberDoesNotAdvanceTheVersionWhenNothingChanged(t *testing.T) {
	database := setupDB(t)
	repo := pgorg.NewUserRepo(database)
	tenant := seedTenant(t, database, "acme")
	member := seedUser(t, database, tenant.ID(), "a@example.com")
	before, err := repo.ByID(context.Background(), member.ID())
	require.NoError(t, err)

	err = repo.ChangeMember(context.Background(), tenant.ID(), member.ID(), func(found *useragg.User, others uservo.OtherAdministrators) error {
		return found.ChangeRole(before.Role(), others, testTime.Add(time.Hour))
	})

	require.NoError(t, err)
	got, err := repo.ByID(context.Background(), member.ID())
	require.NoError(t, err)
	assert.Equal(t, before.Version(), got.Version())
}

func TestChangeMemberSavesNothingWhenTheFunctionFails(t *testing.T) {
	database := setupDB(t)
	repo := pgorg.NewUserRepo(database)
	tenant := seedTenant(t, database, "acme")
	last := seedUser(t, database, tenant.ID(), "a@example.com")

	err := repo.ChangeMember(context.Background(), tenant.ID(), last.ID(), func(found *useragg.User, others uservo.OtherAdministrators) error {
		return found.ChangeRole(uservo.RoleViewer, others, testTime)
	})

	require.ErrorIs(t, err, useragg.ErrLastAdministrator)
	got, err := repo.ByID(context.Background(), last.ID())
	require.NoError(t, err)
	assert.True(t, got.Role().IsAdmin())
	assert.Equal(t, 1, got.Version())
}

func TestChangeMemberDoesNotFindWhoBelongsToAnotherOrganization(t *testing.T) {
	database := setupDB(t)
	repo := pgorg.NewUserRepo(database)
	tenant := seedTenant(t, database, "acme")
	elsewhere := seedTenant(t, database, "elsewhere")
	stranger := seedUser(t, database, elsewhere.ID(), "a@example.com")
	called := false

	for _, id := range []uservo.UserID{stranger.ID(), uservo.NewUserID(uuid.New())} {
		err := repo.ChangeMember(context.Background(), tenant.ID(), id, func(*useragg.User, uservo.OtherAdministrators) error {
			called = true
			return nil
		})
		require.ErrorIs(t, err, useragg.ErrUserNotFound)
	}
	assert.False(t, called)
	got, err := repo.ByID(context.Background(), stranger.ID())
	require.NoError(t, err)
	assert.Equal(t, 1, got.Version())
}

func TestChangeMemberDoesNotFindWhoBelongsToAnUnknownOrganization(t *testing.T) {
	database := setupDB(t)
	repo := pgorg.NewUserRepo(database)
	tenant := seedTenant(t, database, "acme")
	member := seedUser(t, database, tenant.ID(), "a@example.com")

	err := repo.ChangeMember(context.Background(), tenantvo.NewTenantID(uuid.New()), member.ID(), func(*useragg.User, uservo.OtherAdministrators) error {
		return nil
	})

	require.ErrorIs(t, err, useragg.ErrUserNotFound)
}

func TestChangeMemberRefusesToRunInsideAnotherTransaction(t *testing.T) {
	database := setupDB(t)
	tenant := seedTenant(t, database, "acme")
	member := seedUser(t, database, tenant.ID(), "a@example.com")
	transaction, err := database.BeginTx(context.Background(), nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, transaction.Rollback()) })

	err = pgorg.NewUserRepo(transaction).ChangeMember(context.Background(), tenant.ID(), member.ID(), func(*useragg.User, uservo.OtherAdministrators) error {
		return nil
	})

	require.Error(t, err)
}

func TestChangeMemberKeepsAnAdministratorWhenTwoTakeEachOtherOutAtOnce(t *testing.T) {
	database := setupDB(t)
	repo := pgorg.NewUserRepo(database)
	for round := range 20 {
		tenant := seedTenant(t, database, fmt.Sprintf("round-%d", round))
		first := seedUser(t, database, tenant.ID(), "a@example.com")
		second := seedUser(t, database, tenant.ID(), "b@example.com")

		var group sync.WaitGroup
		results := make([]error, 2)
		for index, target := range []useragg.User{first, second} {
			group.Add(1)
			go func() {
				defer group.Done()
				results[index] = repo.ChangeMember(context.Background(), tenant.ID(), target.ID(), func(found *useragg.User, others uservo.OtherAdministrators) error {
					return found.Deactivate(others, testTime)
				})
			}()
		}
		group.Wait()

		refused := 0
		for _, result := range results {
			if errors.Is(result, useragg.ErrLastAdministrator) {
				refused++
			} else {
				require.NoError(t, result, "round %d", round)
			}
		}
		assert.Equal(t, 1, refused, "round %d", round)
		gotFirst, err := repo.ByID(context.Background(), first.ID())
		require.NoError(t, err)
		gotSecond, err := repo.ByID(context.Background(), second.ID())
		require.NoError(t, err)
		assert.NotEqual(t, gotFirst.IsActive(), gotSecond.IsActive(), "round %d: exactly one administrator remains", round)
	}
}

func TestChangeMemberKeepsAnAdministratorWhenTwoDemoteEachOtherAtOnce(t *testing.T) {
	database := setupDB(t)
	repo := pgorg.NewUserRepo(database)
	for round := range 20 {
		tenant := seedTenant(t, database, fmt.Sprintf("demote-%d", round))
		first := seedUser(t, database, tenant.ID(), "a@example.com")
		second := seedUser(t, database, tenant.ID(), "b@example.com")

		var group sync.WaitGroup
		results := make([]error, 2)
		for index, target := range []useragg.User{first, second} {
			group.Add(1)
			go func() {
				defer group.Done()
				results[index] = repo.ChangeMember(context.Background(), tenant.ID(), target.ID(), func(found *useragg.User, others uservo.OtherAdministrators) error {
					return found.ChangeRole(uservo.RoleViewer, others, testTime)
				})
			}()
		}
		group.Wait()
		for _, result := range results {
			if result != nil {
				require.ErrorIs(t, result, useragg.ErrLastAdministrator, "round %d", round)
			}
		}

		remaining := 0
		for _, target := range []useragg.User{first, second} {
			got, err := repo.ByID(context.Background(), target.ID())
			require.NoError(t, err)
			if got.Role().IsAdmin() {
				remaining++
			}
		}
		assert.Equal(t, 1, remaining, "round %d", round)
	}
}

func TestReactivatingAMemberStoresSinceWhenTheyAreActive(t *testing.T) {
	database := setupDB(t)
	repo := pgorg.NewUserRepo(database)
	tenant := seedTenant(t, database, "acme")
	seedUser(t, database, tenant.ID(), "keeps@example.com")
	member := seedUser(t, database, tenant.ID(), "a@example.com")
	created, err := repo.ByID(context.Background(), member.ID())
	require.NoError(t, err)
	assert.True(t, created.ActiveSince().Equal(testTime), "a new member is active since they were created")
	require.NoError(t, repo.ChangeMember(context.Background(), tenant.ID(), member.ID(), func(found *useragg.User, others uservo.OtherAdministrators) error {
		return found.Deactivate(others, testTime.Add(time.Hour))
	}))

	reactivatedAt := testTime.Add(2 * time.Hour)
	require.NoError(t, repo.ChangeMember(context.Background(), tenant.ID(), member.ID(), func(found *useragg.User, _ uservo.OtherAdministrators) error {
		return found.Reactivate(reactivatedAt)
	}))

	got, err := repo.ByID(context.Background(), member.ID())
	require.NoError(t, err)
	assert.True(t, got.IsActive())
	assert.True(t, got.ActiveSince().Equal(reactivatedAt))
	assert.True(t, got.CreatedAt().Equal(testTime))
}
