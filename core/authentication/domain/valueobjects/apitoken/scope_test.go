package apitoken_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

func TestNewScope(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		want    apitoken.Scope
		wantErr bool
	}{
		{name: "ingest", value: "ingest", want: apitoken.ScopeIngest},
		{name: "read", value: "read", want: apitoken.ScopeRead},
		{name: "admin", value: "admin", want: apitoken.ScopeAdmin},
		{name: "project_sync", value: "project_sync", want: apitoken.ScopeProjectSync},
		{name: "uppercase normalised", value: "ADMIN", want: apitoken.ScopeAdmin},
		{name: "whitespace trimmed", value: " read ", want: apitoken.ScopeRead},
		{name: "empty rejected", value: "", wantErr: true},
		{name: "unknown rejected", value: "write", wantErr: true},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			scope, err := apitoken.NewScope(tcase.value)
			if tcase.wantErr {
				require.Error(t, err)
				assert.ErrorIs(t, err, apitoken.ErrInvalid)
				return
			}
			require.NoError(t, err)
			assert.True(t, tcase.want.Equal(scope))
		})
	}
}

func TestScopeString(t *testing.T) {
	assert.Equal(t, "ingest", apitoken.ScopeIngest.String())
	assert.Equal(t, "read", apitoken.ScopeRead.String())
	assert.Equal(t, "admin", apitoken.ScopeAdmin.String())
	assert.Equal(t, "project_sync", apitoken.ScopeProjectSync.String())
}

func TestScopesContain(t *testing.T) {
	scopes := []apitoken.Scope{apitoken.ScopeRead, apitoken.ScopeIngest}
	assert.True(t, apitoken.Scopes(scopes).Contains(apitoken.ScopeRead))
	assert.True(t, apitoken.Scopes(scopes).Contains(apitoken.ScopeIngest))
	assert.False(t, apitoken.Scopes(scopes).Contains(apitoken.ScopeAdmin))
	assert.False(t, apitoken.Scopes(nil).Contains(apitoken.ScopeRead))
}

func TestScopeGrantableTo(t *testing.T) {
	tests := []struct {
		scope      apitoken.Scope
		admin      bool
		maintainer bool
		viewer     bool
	}{
		{scope: apitoken.ScopeRead, admin: true, maintainer: true, viewer: true},
		{scope: apitoken.ScopeIngest, admin: true, maintainer: true, viewer: false},
		{scope: apitoken.ScopeProjectSync, admin: true, maintainer: false, viewer: false},
		{scope: apitoken.ScopeAdmin, admin: true, maintainer: false, viewer: false},
	}

	for _, tcase := range tests {
		t.Run(tcase.scope.String(), func(t *testing.T) {
			assert.Equal(t, tcase.admin, tcase.scope.GrantableTo(user.RoleAdmin), "admin")
			assert.Equal(t, tcase.maintainer, tcase.scope.GrantableTo(user.RoleMaintainer), "maintainer")
			assert.Equal(t, tcase.viewer, tcase.scope.GrantableTo(user.RoleViewer), "viewer")
		})
	}
}

func TestScopesGrantableTo(t *testing.T) {
	all := apitoken.Scopes{apitoken.ScopeIngest, apitoken.ScopeRead, apitoken.ScopeProjectSync, apitoken.ScopeAdmin}

	assert.Equal(t, all, all.GrantableTo(user.RoleAdmin))
	assert.Equal(t, apitoken.Scopes{apitoken.ScopeIngest, apitoken.ScopeRead}, all.GrantableTo(user.RoleMaintainer))
	assert.Equal(t, apitoken.Scopes{apitoken.ScopeRead}, all.GrantableTo(user.RoleViewer))
	assert.Empty(t, apitoken.Scopes{apitoken.ScopeAdmin}.GrantableTo(user.RoleViewer))
	assert.Empty(t, apitoken.Scopes(nil).GrantableTo(user.RoleAdmin))
}

func TestScopeGives(t *testing.T) {
	tests := []struct {
		scope apitoken.Scope
		want  []string
	}{
		{scope: apitoken.ScopeRead, want: []string{"view_results", "read_for_judging"}},
		{scope: apitoken.ScopeIngest, want: []string{"read_for_judging", "submit_results"}},
		{scope: apitoken.ScopeProjectSync, want: []string{"sync_projects"}},
		{scope: apitoken.ScopeAdmin, want: []string{"view_results", "read_for_judging", "administer_projects", "manage_people", "manage_own_credentials"}},
	}
	for _, tcase := range tests {
		t.Run(tcase.scope.String(), func(t *testing.T) {
			assert.Equal(t, tcase.want, tcase.scope.Gives().Strings())
		})
	}
}

func TestAScopeIsGrantableToARoleThatMayEverythingItGives(t *testing.T) {
	for _, scope := range []apitoken.Scope{apitoken.ScopeRead, apitoken.ScopeIngest, apitoken.ScopeProjectSync, apitoken.ScopeAdmin} {
		for _, role := range []user.Role{user.RoleViewer, user.RoleMaintainer, user.RoleAdmin} {
			mayAll := true
			for _, permission := range user.AllPermissions() {
				if scope.Gives().Contains(permission) && !role.May(permission) {
					mayAll = false
				}
			}
			assert.Equal(t, mayAll, scope.GrantableTo(role), "%s to %s", scope, role)
		}
	}
}

func TestScopesGiveWhatEachGives(t *testing.T) {
	given := apitoken.Scopes{apitoken.ScopeIngest, apitoken.ScopeRead}.Give()

	assert.Equal(t, []string{"view_results", "read_for_judging", "submit_results"}, given.Strings())
	assert.True(t, apitoken.Scopes(nil).Give().IsEmpty())
}

func TestAPersonWithATokenMayOnlyWhatTheScopesTheirRoleMayHoldGive(t *testing.T) {
	tests := []struct {
		name   string
		scopes apitoken.Scopes
		role   user.Role
		want   []string
	}{
		{name: "an administrator's read token only reads", scopes: apitoken.Scopes{apitoken.ScopeRead}, role: user.RoleAdmin, want: []string{"view_results", "read_for_judging"}},
		{name: "an administrator's admin token", scopes: apitoken.Scopes{apitoken.ScopeAdmin}, role: user.RoleAdmin, want: []string{"view_results", "read_for_judging", "administer_projects", "manage_people", "manage_own_credentials"}},
		{name: "a maintainer's ingest token", scopes: apitoken.Scopes{apitoken.ScopeIngest}, role: user.RoleMaintainer, want: []string{"read_for_judging", "submit_results"}},
		{name: "a demoted administrator's admin token gives nothing, the viewer may not hold that scope", scopes: apitoken.Scopes{apitoken.ScopeAdmin}, role: user.RoleViewer, want: []string{}},
		{name: "a demoted administrator's project_sync token keeps nothing", scopes: apitoken.Scopes{apitoken.ScopeProjectSync}, role: user.RoleMaintainer, want: []string{}},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			assert.Equal(t, tcase.want, tcase.scopes.Permit(tcase.role).Strings())
		})
	}
}

func TestScopesSayWhyTheyDoNotAllowAPermission(t *testing.T) {
	tests := []struct {
		name       string
		scopes     apitoken.Scopes
		permission user.Permission
		want       string
	}{
		{name: "the scope that gives it is missing", scopes: apitoken.Scopes{apitoken.ScopeAdmin}, permission: user.PermissionSubmitResults, want: "it needs the ingest scope"},
		{name: "two scopes give it", scopes: apitoken.Scopes{apitoken.ScopeIngest}, permission: user.PermissionViewResults, want: "it needs the read or admin scope"},
		{name: "a token with no scope at all", scopes: nil, permission: user.PermissionSyncProjects, want: "it needs the project_sync scope"},
		{name: "the scope is there and the role of the owner does not reach", scopes: apitoken.Scopes{apitoken.ScopeAdmin}, permission: user.PermissionManagePeople, want: "the role of its owner does not allow it"},
		{name: "no scope gives the permission to make administrators", scopes: apitoken.Scopes{apitoken.ScopeAdmin}, permission: user.PermissionMakeAdministrators, want: "no scope of a token gives it: sign in as an administrator to do it"},
		{name: "a token with every scope still cannot make administrators", scopes: apitoken.Scopes{apitoken.ScopeRead, apitoken.ScopeIngest, apitoken.ScopeProjectSync, apitoken.ScopeAdmin}, permission: user.PermissionMakeAdministrators, want: "no scope of a token gives it: sign in as an administrator to do it"},
		{name: "one of two scopes that give it is enough to blame the role", scopes: apitoken.Scopes{apitoken.ScopeRead, apitoken.ScopeAdmin}, permission: user.PermissionViewResults, want: "the role of its owner does not allow it"},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			assert.Equal(t, tcase.want, tcase.scopes.WhyNot(tcase.permission))
		})
	}
}

func TestNoScopeGivesThePermissionToMakeAdministrators(t *testing.T) {
	for _, scope := range []apitoken.Scope{apitoken.ScopeRead, apitoken.ScopeIngest, apitoken.ScopeProjectSync, apitoken.ScopeAdmin} {
		assert.False(t, scope.Gives().Contains(user.PermissionMakeAdministrators), scope.String())
		assert.False(t, apitoken.Scopes{scope}.Permit(user.RoleAdmin).Contains(user.PermissionMakeAdministrators), scope.String())
	}
}
