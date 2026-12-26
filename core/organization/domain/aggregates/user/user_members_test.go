package user_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/organization/organizationtest"
)

func otherAdministrators(t *testing.T, count int) uservo.OtherAdministrators {
	t.Helper()
	others, err := uservo.NewOtherAdministrators(count)
	require.NoError(t, err)
	return others
}

func memberWith(t *testing.T, role uservo.Role) user.User {
	t.Helper()
	input := validUserInput(t)
	member, err := user.NewUser(input.tenantID, input.email, organizationtest.UserDisplayName(t, input.displayName), role, input.createdAt)
	require.NoError(t, err)
	member.ClearEvents()
	return member
}

func TestUserChangeRole(t *testing.T) {
	member := memberWith(t, uservo.RoleViewer)
	changedAt := testTime.Add(time.Hour)

	require.NoError(t, member.ChangeRole(uservo.RoleMaintainer, otherAdministrators(t, 0), changedAt))

	assert.True(t, member.Role().Equal(uservo.RoleMaintainer))
	events := member.Events()
	require.Len(t, events, 1)
	changed, ok := events[0].(user.UserRoleChanged)
	require.True(t, ok)
	assert.True(t, changed.UserID().Equal(member.ID()))
	assert.True(t, changed.Previous().Equal(uservo.RoleViewer))
	assert.True(t, changed.Role().Equal(uservo.RoleMaintainer))
	assert.Equal(t, changedAt, changed.OccurredAt())
	assert.Equal(t, user.EventNameUserRoleChanged, changed.EventName())
}

func TestUserChangeRoleToTheSameRoleChangesNothing(t *testing.T) {
	member := memberWith(t, uservo.RoleMaintainer)

	require.NoError(t, member.ChangeRole(uservo.RoleMaintainer, otherAdministrators(t, 0), testTime))

	assert.Empty(t, member.Events())
}

func TestUserChangeRoleRefusesWhatLeavesTheOrganizationWithoutAnAdministrator(t *testing.T) {
	for _, role := range []uservo.Role{uservo.RoleMaintainer, uservo.RoleViewer} {
		t.Run(role.String(), func(t *testing.T) {
			last := memberWith(t, uservo.RoleAdmin)

			err := last.ChangeRole(role, otherAdministrators(t, 0), testTime)

			require.ErrorIs(t, err, user.ErrLastAdministrator)
			assert.True(t, last.Role().Equal(uservo.RoleAdmin))
			assert.Empty(t, last.Events())
		})
	}
}

func TestUserChangeRoleOfAnAdministratorWhenAnotherRemains(t *testing.T) {
	member := memberWith(t, uservo.RoleAdmin)

	require.NoError(t, member.ChangeRole(uservo.RoleViewer, otherAdministrators(t, 1), testTime))

	assert.True(t, member.Role().Equal(uservo.RoleViewer))
}

func TestUserChangeRoleOfAnInactiveAdministratorDoesNotNeedAnother(t *testing.T) {
	member := memberWith(t, uservo.RoleAdmin)
	require.NoError(t, member.Deactivate(otherAdministrators(t, 1), testTime))
	member.ClearEvents()

	require.NoError(t, member.ChangeRole(uservo.RoleViewer, otherAdministrators(t, 0), testTime))

	assert.True(t, member.Role().Equal(uservo.RoleViewer))
}

func TestUserChangeRoleRefusesAnEmptyRoleAndAZeroTime(t *testing.T) {
	member := memberWith(t, uservo.RoleViewer)

	require.ErrorIs(t, member.ChangeRole(uservo.Role{}, otherAdministrators(t, 0), testTime), uservo.ErrInvalidUser)
	require.ErrorIs(t, member.ChangeRole(uservo.RoleAdmin, otherAdministrators(t, 0), time.Time{}), uservo.ErrInvalidUser)
}

func TestUserDeactivateRefusesTheLastAdministrator(t *testing.T) {
	last := memberWith(t, uservo.RoleAdmin)

	err := last.Deactivate(otherAdministrators(t, 0), testTime)

	require.ErrorIs(t, err, user.ErrLastAdministrator)
	assert.True(t, last.IsActive())
	assert.Empty(t, last.Events())
}

func TestUserDeactivateAnAdministratorWhenAnotherRemains(t *testing.T) {
	member := memberWith(t, uservo.RoleAdmin)

	require.NoError(t, member.Deactivate(otherAdministrators(t, 1), testTime))

	assert.False(t, member.IsActive())
}

func TestUserDeactivateAMemberWhoIsNotAnAdministratorNeedsNoOne(t *testing.T) {
	for _, role := range []uservo.Role{uservo.RoleMaintainer, uservo.RoleViewer} {
		member := memberWith(t, role)

		require.NoError(t, member.Deactivate(otherAdministrators(t, 0), testTime), role.String())
	}
}

func TestUserReactivate(t *testing.T) {
	member := memberWith(t, uservo.RoleViewer)
	require.NoError(t, member.Deactivate(otherAdministrators(t, 0), testTime))
	member.ClearEvents()
	changedAt := testTime.Add(time.Hour)

	require.NoError(t, member.Reactivate(changedAt))

	assert.True(t, member.IsActive())
	assert.Equal(t, changedAt, member.ActiveSince())
	events := member.Events()
	require.Len(t, events, 1)
	reactivated, ok := events[0].(user.UserReactivated)
	require.True(t, ok)
	assert.True(t, reactivated.UserID().Equal(member.ID()))
	assert.Equal(t, changedAt, reactivated.OccurredAt())
	assert.Equal(t, user.EventNameUserReactivated, reactivated.EventName())
}

func TestUserDeactivateKeepsSinceWhenTheyWereActive(t *testing.T) {
	member := memberWith(t, uservo.RoleViewer)

	require.NoError(t, member.Deactivate(otherAdministrators(t, 1), testTime.Add(time.Hour)))

	assert.Equal(t, member.CreatedAt(), member.ActiveSince())
}

func TestUserReactivateRefusesAnActiveMemberAndAZeroTime(t *testing.T) {
	active := memberWith(t, uservo.RoleViewer)
	require.ErrorIs(t, active.Reactivate(testTime), uservo.ErrInvalidUser)

	inactive := memberWith(t, uservo.RoleViewer)
	require.NoError(t, inactive.Deactivate(otherAdministrators(t, 0), testTime))
	require.ErrorIs(t, inactive.Reactivate(time.Time{}), uservo.ErrInvalidUser)
}
