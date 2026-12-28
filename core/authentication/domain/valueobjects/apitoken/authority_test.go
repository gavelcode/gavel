package apitoken_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/platform/domain/failure"
)

var authorityNow = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

func TestAuthorityAdmitsWhatItsPermissionsCover(t *testing.T) {
	authority := apitoken.NewAuthority(user.RoleAdmin.Permissions(), time.Time{})

	require.NoError(t, authority.Admits(apitoken.Scopes{apitoken.ScopeIngest, apitoken.ScopeRead, apitoken.ScopeAdmin, apitoken.ScopeProjectSync}, time.Time{}))
}

func TestAuthorityRefusesAScopeThatGivesMoreThanItHas(t *testing.T) {
	authority := apitoken.NewAuthority(apitoken.ScopeAdmin.Gives(), time.Time{})

	for _, scope := range []apitoken.Scope{apitoken.ScopeIngest, apitoken.ScopeProjectSync} {
		err := authority.Admits(apitoken.Scopes{apitoken.ScopeRead, scope}, time.Time{})

		require.ErrorIs(t, err, apitoken.ErrScopeNotGrantable, scope.String())
	}
	require.NoError(t, authority.Admits(apitoken.Scopes{apitoken.ScopeRead, apitoken.ScopeAdmin}, time.Time{}))
}

func TestAuthorityWithAnEndRefusesALaterEndAndNoEnd(t *testing.T) {
	ends := authorityNow.Add(24 * time.Hour)
	authority := apitoken.NewAuthority(user.RoleAdmin.Permissions(), ends)

	require.NoError(t, authority.Admits(apitoken.Scopes{apitoken.ScopeRead}, ends))
	require.NoError(t, authority.Admits(apitoken.Scopes{apitoken.ScopeRead}, ends.Add(-time.Minute)))
	require.ErrorIs(t, authority.Admits(apitoken.Scopes{apitoken.ScopeRead}, ends.Add(time.Second)), apitoken.ErrOutlastsItsIssuer)
	require.ErrorIs(t, authority.Admits(apitoken.Scopes{apitoken.ScopeRead}, time.Time{}), apitoken.ErrOutlastsItsIssuer)
}

func TestAuthorityWithoutAnEndAdmitsAnyEnd(t *testing.T) {
	authority := apitoken.NewAuthority(user.RoleAdmin.Permissions(), time.Time{})

	assert.NoError(t, authority.Admits(apitoken.Scopes{apitoken.ScopeRead}, authorityNow.AddDate(10, 0, 0)))
	assert.NoError(t, authority.Admits(apitoken.Scopes{apitoken.ScopeRead}, time.Time{}))
}

func TestAnEmptyAuthorityAdmitsNothing(t *testing.T) {
	authority := apitoken.NewAuthority(user.Permissions{}, time.Time{})

	require.ErrorIs(t, authority.Admits(apitoken.Scopes{apitoken.ScopeRead}, time.Time{}), apitoken.ErrScopeNotGrantable)
}

func TestAuthoritySaysWhichScopeItDoesNotHaveInPlainWords(t *testing.T) {
	authority := apitoken.NewAuthority(apitoken.ScopeAdmin.Gives(), time.Time{})

	err := authority.Admits(apitoken.Scopes{apitoken.ScopeProjectSync}, time.Time{})

	var classified interface{ Kind() failure.Kind }
	require.ErrorAs(t, err, &classified)
	assert.Equal(t, failure.Forbidden, classified.Kind())
	assert.Equal(t, "this token cannot give the scope project_sync, because it does not have it", err.Error())
}

func TestAuthoritySaysByWhenAnEndMustBeInPlainWords(t *testing.T) {
	ends := authorityNow.Add(24 * time.Hour)
	authority := apitoken.NewAuthority(user.RoleAdmin.Permissions(), ends)

	err := authority.Admits(apitoken.Scopes{apitoken.ScopeRead}, time.Time{})

	assert.Equal(t, "a token cannot outlast the token that issues it: it must end by 2026-06-05T12:00:00Z", err.Error())
}

func TestAScopeRefusedByRoleSaysTheRoleAndTheScope(t *testing.T) {
	err := apitoken.NewScopeNotForRoleError("viewer", "project_sync")

	assert.Equal(t, "the role viewer cannot give the scope project_sync", err.Error())
	require.ErrorIs(t, err, apitoken.ErrScopeNotGrantable)
}
