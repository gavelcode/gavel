package memory_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	useragg "github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/organizationtest"
)

func savedMember(t *testing.T, repo *memorg.UserRepository, tenantID tenantvo.TenantID, email string, role uservo.Role) useragg.User {
	t.Helper()
	created, err := useragg.NewUser(tenantID, organizationtest.UserEmail(t, email), organizationtest.UserDisplayName(t, "Person"), role, testTime)
	require.NoError(t, err)
	created.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), created))
	return created
}

func TestChangeMemberGivesTheMemberAndHowManyActiveAdministratorsRemain(t *testing.T) {
	repo := memorg.NewUserRepository()
	tenantID := tenantvo.NewTenantID(uuid.New())
	someone := savedMember(t, repo, tenantID, "a@example.com", uservo.RoleAdmin)
	savedMember(t, repo, tenantID, "b@example.com", uservo.RoleAdmin)
	savedMember(t, repo, tenantID, "viewer@example.com", uservo.RoleViewer)
	gone := savedMember(t, repo, tenantID, "gone@example.com", uservo.RoleAdmin)
	elsewhere := tenantvo.NewTenantID(uuid.New())
	savedMember(t, repo, elsewhere, "z@example.com", uservo.RoleAdmin)
	stored, err := repo.ByID(context.Background(), gone.ID())
	require.NoError(t, err)
	require.NoError(t, stored.Deactivate(organizationtest.OtherAdministrators(t, 1), testTime))
	require.NoError(t, repo.Save(context.Background(), stored))

	var seen uservo.OtherAdministrators
	err = repo.ChangeMember(context.Background(), tenantID, someone.ID(), func(member *useragg.User, others uservo.OtherAdministrators) error {
		assert.True(t, member.ID().Equal(someone.ID()))
		seen = others
		return nil
	})

	require.NoError(t, err)
	assert.Equal(t, 1, seen.Count())
}

func TestChangeMemberSavesWhatTheFunctionChanged(t *testing.T) {
	repo := memorg.NewUserRepository()
	tenantID := tenantvo.NewTenantID(uuid.New())
	member := savedMember(t, repo, tenantID, "a@example.com", uservo.RoleViewer)

	err := repo.ChangeMember(context.Background(), tenantID, member.ID(), func(found *useragg.User, others uservo.OtherAdministrators) error {
		return found.ChangeRole(uservo.RoleMaintainer, others, testTime.Add(time.Hour))
	})

	require.NoError(t, err)
	got, err := repo.ByID(context.Background(), member.ID())
	require.NoError(t, err)
	assert.True(t, got.Role().Equal(uservo.RoleMaintainer))
	assert.Equal(t, 2, got.Version())
}

func TestChangeMemberDoesNotAdvanceTheVersionWhenNothingChanged(t *testing.T) {
	repo := memorg.NewUserRepository()
	tenantID := tenantvo.NewTenantID(uuid.New())
	member := savedMember(t, repo, tenantID, "a@example.com", uservo.RoleViewer)

	err := repo.ChangeMember(context.Background(), tenantID, member.ID(), func(found *useragg.User, others uservo.OtherAdministrators) error {
		return found.ChangeRole(uservo.RoleViewer, others, testTime.Add(time.Hour))
	})

	require.NoError(t, err)
	got, err := repo.ByID(context.Background(), member.ID())
	require.NoError(t, err)
	assert.Equal(t, 1, got.Version())
}

func TestChangeMemberSavesNothingWhenTheFunctionFails(t *testing.T) {
	repo := memorg.NewUserRepository()
	tenantID := tenantvo.NewTenantID(uuid.New())
	last := savedMember(t, repo, tenantID, "a@example.com", uservo.RoleAdmin)

	err := repo.ChangeMember(context.Background(), tenantID, last.ID(), func(found *useragg.User, others uservo.OtherAdministrators) error {
		return found.ChangeRole(uservo.RoleViewer, others, testTime)
	})

	require.ErrorIs(t, err, useragg.ErrLastAdministrator)
	got, err := repo.ByID(context.Background(), last.ID())
	require.NoError(t, err)
	assert.True(t, got.Role().IsAdmin())
	assert.Equal(t, 1, got.Version())
}

func TestChangeMemberDoesNotFindWhoBelongsToAnotherOrganization(t *testing.T) {
	repo := memorg.NewUserRepository()
	tenantID := tenantvo.NewTenantID(uuid.New())
	stranger := savedMember(t, repo, tenantvo.NewTenantID(uuid.New()), "a@example.com", uservo.RoleViewer)
	called := false

	for _, id := range []uservo.UserID{stranger.ID(), uservo.NewUserID(uuid.New())} {
		err := repo.ChangeMember(context.Background(), tenantID, id, func(*useragg.User, uservo.OtherAdministrators) error {
			called = true
			return nil
		})
		require.ErrorIs(t, err, useragg.ErrUserNotFound)
	}
	assert.False(t, called)
}

func TestChangeMemberKeepsAnAdministratorWhenTwoTakeEachOtherOutAtOnce(t *testing.T) {
	for round := range 20 {
		repo := memorg.NewUserRepository()
		tenantID := tenantvo.NewTenantID(uuid.New())
		first := savedMember(t, repo, tenantID, "a@example.com", uservo.RoleAdmin)
		second := savedMember(t, repo, tenantID, "b@example.com", uservo.RoleAdmin)

		var group sync.WaitGroup
		results := make([]error, 2)
		for index, target := range []useragg.User{first, second} {
			group.Add(1)
			go func() {
				defer group.Done()
				results[index] = repo.ChangeMember(context.Background(), tenantID, target.ID(), func(found *useragg.User, others uservo.OtherAdministrators) error {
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
		active, err := repo.ByID(context.Background(), first.ID())
		require.NoError(t, err)
		other, err := repo.ByID(context.Background(), second.ID())
		require.NoError(t, err)
		assert.True(t, active.IsActive() != other.IsActive(), "round %d: exactly one administrator remains", round)
	}
}
