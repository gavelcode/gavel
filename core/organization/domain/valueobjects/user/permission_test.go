package user_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

func TestNewPermission(t *testing.T) {
	for _, permission := range user.AllPermissions() {
		parsed, err := user.NewPermission(permission.String())
		require.NoError(t, err, permission.String())
		assert.True(t, permission.Equal(parsed))
	}
	_, err := user.NewPermission("rule_the_world")
	require.ErrorIs(t, err, user.ErrInvalidUser)
	_, err = user.NewPermission("")
	require.ErrorIs(t, err, user.ErrInvalidUser)
}

func TestPermissionsSayWhatTheyAllowInPlainWords(t *testing.T) {
	assert.Equal(t, "view results", user.PermissionViewResults.Words())
	assert.Equal(t, "submit results", user.PermissionSubmitResults.Words())
	assert.Equal(t, "keep projects in step with their configuration", user.PermissionSyncProjects.Words())
	assert.Equal(t, "administer projects and gavelspaces", user.PermissionAdministerProjects.Words())
	assert.Equal(t, "manage people", user.PermissionManagePeople.Words())
	assert.Equal(t, "manage one's own credentials", user.PermissionManageOwnCredentials.Words())
	assert.Equal(t, "read what is needed to judge a run", user.PermissionReadForJudging.Words())
}

func TestRoleMay(t *testing.T) {
	table := map[string]map[user.Permission]bool{
		"viewer": {
			user.PermissionViewResults:          true,
			user.PermissionReadForJudging:       true,
			user.PermissionManageOwnCredentials: true,
		},
		"maintainer": {
			user.PermissionViewResults:          true,
			user.PermissionReadForJudging:       true,
			user.PermissionManageOwnCredentials: true,
			user.PermissionSubmitResults:        true,
		},
		"admin": {
			user.PermissionViewResults:          true,
			user.PermissionReadForJudging:       true,
			user.PermissionManageOwnCredentials: true,
			user.PermissionSubmitResults:        true,
			user.PermissionSyncProjects:         true,
			user.PermissionAdministerProjects:   true,
			user.PermissionManagePeople:         true,
		},
	}
	for roleName, granted := range table {
		role, err := user.NewRole(roleName)
		require.NoError(t, err)
		for _, permission := range user.AllPermissions() {
			assert.Equal(t, granted[permission], role.May(permission), "%s and %s", roleName, permission.String())
		}
	}
}

func TestAnEmptyRoleMayNothing(t *testing.T) {
	for _, permission := range user.AllPermissions() {
		assert.False(t, user.Role{}.May(permission), permission.String())
	}
}

func TestRolePermissionsListWhatTheRoleMay(t *testing.T) {
	for _, role := range []user.Role{user.RoleViewer, user.RoleMaintainer, user.RoleAdmin} {
		listed := role.Permissions()
		for _, permission := range user.AllPermissions() {
			assert.Equal(t, role.May(permission), listed.Contains(permission), "%s and %s", role.String(), permission.String())
		}
	}
}

func TestPermissionsWithinKeepOnlyWhatBothHold(t *testing.T) {
	held := user.RoleAdmin.Permissions()
	limit := user.NewPermissions(user.PermissionViewResults, user.PermissionSubmitResults)

	kept := held.Within(limit)

	assert.True(t, kept.Contains(user.PermissionViewResults))
	assert.True(t, kept.Contains(user.PermissionSubmitResults))
	assert.False(t, kept.Contains(user.PermissionManagePeople))
	assert.False(t, user.RoleViewer.Permissions().Within(limit).Contains(user.PermissionSubmitResults))
}

func TestPermissionsStringsAreInTheOrderOfTheList(t *testing.T) {
	assert.Equal(t, []string{"view_results", "read_for_judging", "manage_own_credentials"}, user.RoleViewer.Permissions().Strings())
}

func TestPermissionsAreImmutable(t *testing.T) {
	listed := user.RoleViewer.Permissions()
	listed.Strings()[0] = "tampered"
	assert.True(t, user.RoleViewer.May(user.PermissionViewResults))
	assert.Equal(t, "view_results", user.RoleViewer.Permissions().Strings()[0])
}

func TestPermissionsAllInSaysWhetherTheLimitHoldsEveryOne(t *testing.T) {
	limit := user.NewPermissions(user.PermissionViewResults, user.PermissionSubmitResults)

	assert.True(t, user.NewPermissions(user.PermissionViewResults).AllIn(limit))
	assert.True(t, user.NewPermissions().AllIn(limit))
	assert.False(t, user.NewPermissions(user.PermissionViewResults, user.PermissionManagePeople).AllIn(limit))
}
