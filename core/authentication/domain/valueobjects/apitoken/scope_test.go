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

func TestScopesEffective(t *testing.T) {
	tests := []struct {
		name string
		held apitoken.Scopes
		want apitoken.Scopes
	}{
		{name: "admin includes read", held: apitoken.Scopes{apitoken.ScopeAdmin}, want: apitoken.Scopes{apitoken.ScopeAdmin, apitoken.ScopeRead}},
		{name: "admin with read is not duplicated", held: apitoken.Scopes{apitoken.ScopeRead, apitoken.ScopeAdmin}, want: apitoken.Scopes{apitoken.ScopeRead, apitoken.ScopeAdmin}},
		{name: "ingest includes nothing", held: apitoken.Scopes{apitoken.ScopeIngest}, want: apitoken.Scopes{apitoken.ScopeIngest}},
		{name: "project_sync includes nothing", held: apitoken.Scopes{apitoken.ScopeProjectSync}, want: apitoken.Scopes{apitoken.ScopeProjectSync}},
		{name: "read includes nothing", held: apitoken.Scopes{apitoken.ScopeRead}, want: apitoken.Scopes{apitoken.ScopeRead}},
		{name: "no scopes stay none", held: nil, want: nil},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			got := tcase.held.Effective()

			assert.Equal(t, tcase.want, got)
		})
	}
}

func TestScopesEffectiveDoesNotChangeTheHeldScopes(t *testing.T) {
	held := make(apitoken.Scopes, 1, 4)
	held[0] = apitoken.ScopeAdmin

	_ = held.Effective()

	assert.Equal(t, apitoken.Scopes{apitoken.ScopeAdmin}, held)
	assert.False(t, held.Contains(apitoken.ScopeRead))
}
