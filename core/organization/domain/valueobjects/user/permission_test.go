package user_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/platform/domain/failure"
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
	assert.Equal(t, "make somebody an administrator", user.PermissionMakeAdministrators.Words())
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
			user.PermissionMakeAdministrators:   true,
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

func TestOnlyAnAdministratorRoleMakesAdministrators(t *testing.T) {
	assert.True(t, user.RoleAdmin.Permissions().Contains(user.PermissionMakeAdministrators))
	assert.False(t, user.RoleMaintainer.Permissions().Contains(user.PermissionMakeAdministrators))
	assert.False(t, user.RoleViewer.Permissions().Contains(user.PermissionMakeAdministrators))
}

func TestRoleIsGivenOnlyByWhoMayDoIt(t *testing.T) {
	people := user.NewPermissions(user.PermissionManagePeople)
	administrators := user.NewPermissions(user.PermissionManagePeople, user.PermissionMakeAdministrators)
	nobody := user.NewPermissions()
	tests := []struct {
		name   string
		role   user.Role
		asker  user.Permissions
		wanted bool
	}{
		{name: "who manages people gives a viewer", role: user.RoleViewer, asker: people, wanted: true},
		{name: "who manages people gives a maintainer", role: user.RoleMaintainer, asker: people, wanted: true},
		{name: "who manages people alone does not give admin", role: user.RoleAdmin, asker: people, wanted: false},
		{name: "who makes administrators gives admin", role: user.RoleAdmin, asker: administrators, wanted: true},
		{name: "who only manages nobody does not give admin", role: user.RoleAdmin, asker: nobody, wanted: false},
		{name: "who manages nobody gives a viewer nothing", role: user.RoleViewer, asker: nobody, wanted: false},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			assert.Equal(t, tcase.wanted, tcase.role.CheckGivenBy(tcase.asker) == nil)
		})
	}
}

func TestRoleRefusalSaysWhatTheAskerLacks(t *testing.T) {
	require.ErrorIs(t, user.RoleAdmin.CheckGivenBy(user.NewPermissions(user.PermissionManagePeople)), user.ErrNotAllowedToMakeAdministrators)
	require.ErrorIs(t, user.RoleViewer.CheckGivenBy(user.NewPermissions()), user.ErrNotAllowedToManagePeople)
	assert.Equal(t, failure.Forbidden, failure.Of(user.ErrNotAllowedToMakeAdministrators))
	assert.Equal(t, failure.Forbidden, failure.Of(user.ErrNotAllowedToManagePeople))
}

func TestPermissionsAreReadFromTheirNames(t *testing.T) {
	read := user.PermissionsNamed([]string{"manage_people", "make_administrators", "rule_the_world"})

	assert.Equal(t, []string{"manage_people", "make_administrators"}, read.Strings())
}
