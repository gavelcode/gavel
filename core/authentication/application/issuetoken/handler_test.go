package issuetoken_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/issuetoken"
	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/apitoken"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/platform/application/apperr"
)

var (
	testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)
)

func newHandler(world authenticationtest.World, tokens *memauth.APITokenRepository) *issuetoken.Handler {
	return issuetoken.NewHandler(world.Members, world.Credentials, tokens, memauth.NewFakeSecretGenerator())
}

func TestExecuteIssuesToken(t *testing.T) {
	world := authenticationtest.NewWorld(t, testTime)
	tokens := memauth.NewAPITokenRepository()
	foundUser := world.Member(t, "alice@example.com", uservo.RoleAdmin, false)

	cmd, err := issuetoken.NewCommand(foundUser.ID().String(), "ci-bot", []string{"ingest", "read"}, testTime, days(1), adminAsker())
	require.NoError(t, err)

	result, err := newHandler(world, tokens).Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.NotEmpty(t, result.TokenID)
	assert.Equal(t, foundUser.ID().String(), result.UserID)
	assert.Equal(t, world.Tenant.ID().String(), result.TenantID)
	assert.Equal(t, "ci-bot", result.Name)
	assert.Equal(t, []string{"ingest", "read"}, result.Scopes)
	assert.NotEmpty(t, result.PlainSecret, "plaintext must be returned exactly once")
	assert.NotEmpty(t, result.TokenPrefix)
	require.Len(t, result.Events, 1)
	assert.Equal(t, apitoken.EventNameIssued, result.Events[0].Name)

	id, err := apitokenvo.ParseAPITokenID(result.TokenID)
	require.NoError(t, err)
	saved, err := tokens.ByID(context.Background(), id)
	require.NoError(t, err)
	assert.False(t, saved.IsRevoked())
}

func TestExecuteRejectsInactiveUser(t *testing.T) {
	world := authenticationtest.NewWorld(t, testTime)
	foundUser := world.Member(t, "alice@example.com", uservo.RoleAdmin, false)
	world.Deactivate(t, foundUser)

	cmd, err := issuetoken.NewCommand(foundUser.ID().String(), "ci-bot", []string{"ingest"}, testTime, days(1), adminAsker())
	require.NoError(t, err)
	_, err = newHandler(world, memauth.NewAPITokenRepository()).Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.ErrorIs(t, err, apitokenvo.ErrInvalid)
}

func TestExecuteRejectsAMemberOfASuspendedTenant(t *testing.T) {
	world := authenticationtest.NewWorld(t, testTime)
	foundUser := world.Member(t, "alice@example.com", uservo.RoleAdmin, false)
	world.Suspend(t)
	tokens := memauth.NewAPITokenRepository()

	cmd, err := issuetoken.NewCommand(foundUser.ID().String(), "ci-bot", []string{"read"}, testTime, days(1), adminAsker())
	require.NoError(t, err)
	_, err = newHandler(world, tokens).Execute(context.Background(), cmd)

	require.ErrorIs(t, err, apitokenvo.ErrInvalid)
	saved, _, listErr := memauth.NewAPITokenFinder(tokens).ListOfUser(context.Background(), foundUser.ID(), 50, 0)
	require.NoError(t, listErr)
	assert.Empty(t, saved)
}

func TestExecuteRejectsAMemberWhoMustChangeThePassword(t *testing.T) {
	world := authenticationtest.NewWorld(t, testTime)
	foundUser := world.Member(t, "alice@example.com", uservo.RoleAdmin, true)
	tokens := memauth.NewAPITokenRepository()

	cmd, err := issuetoken.NewCommand(foundUser.ID().String(), "ci-bot", []string{"read"}, testTime, days(1), adminAsker())
	require.NoError(t, err)
	_, err = newHandler(world, tokens).Execute(context.Background(), cmd)

	require.ErrorIs(t, err, issuetoken.ErrPasswordMustChange)
	assert.Equal(t, apperr.Forbidden, apperr.Of(err))
	saved, _, listErr := memauth.NewAPITokenFinder(tokens).ListOfUser(context.Background(), foundUser.ID(), 50, 0)
	require.NoError(t, listErr)
	assert.Empty(t, saved)
}

func TestExecuteRejectsMissingUser(t *testing.T) {
	world := authenticationtest.NewWorld(t, testTime)

	cmd, err := issuetoken.NewCommand(uuid.NewString(), "ci-bot", []string{"ingest"}, testTime, days(1), adminAsker())
	require.NoError(t, err)
	_, err = newHandler(world, memauth.NewAPITokenRepository()).Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.ErrorIs(t, err, members.ErrMemberNotFound)
}

func TestExecuteRejectsUnknownScope(t *testing.T) {
	world := authenticationtest.NewWorld(t, testTime)
	foundUser := world.Member(t, "alice@example.com", uservo.RoleAdmin, false)

	cmd, err := issuetoken.NewCommand(foundUser.ID().String(), "ci-bot", []string{"write"}, testTime, days(1), adminAsker())
	require.NoError(t, err)
	_, err = newHandler(world, memauth.NewAPITokenRepository()).Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.ErrorIs(t, err, apitokenvo.ErrInvalid)
}

func TestNewCommandRejectsInvalidInputs(t *testing.T) {
	tests := []struct {
		name string
		fn   func() (issuetoken.Command, error)
	}{
		{name: "empty user", fn: func() (issuetoken.Command, error) {
			return issuetoken.NewCommand("", "n", []string{"read"}, testTime, apitokenvo.NoDuration(), adminAsker())
		}},
		{name: "empty name", fn: func() (issuetoken.Command, error) {
			return issuetoken.NewCommand(uuid.NewString(), "", []string{"read"}, testTime, apitokenvo.NoDuration(), adminAsker())
		}},
		{name: "empty scopes", fn: func() (issuetoken.Command, error) {
			return issuetoken.NewCommand(uuid.NewString(), "n", nil, testTime, apitokenvo.NoDuration(), adminAsker())
		}},
		{name: "zero time", fn: func() (issuetoken.Command, error) {
			return issuetoken.NewCommand(uuid.NewString(), "n", []string{"read"}, time.Time{}, apitokenvo.NoDuration(), adminAsker())
		}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := testCase.fn()
			require.Error(t, err)
			assert.ErrorIs(t, err, issuetoken.ErrInvalidCommand)
		})
	}
}

func TestExecuteGrantsScopesByRole(t *testing.T) {
	granted := map[string][]string{
		"admin":      {"read", "ingest", "project_sync", "admin"},
		"maintainer": {"read", "ingest"},
		"viewer":     {"read"},
	}
	roles := []uservo.Role{uservo.RoleAdmin, uservo.RoleMaintainer, uservo.RoleViewer}
	scopes := []apitokenvo.Scope{apitokenvo.ScopeIngest, apitokenvo.ScopeRead, apitokenvo.ScopeProjectSync, apitokenvo.ScopeAdmin}

	for _, role := range roles {
		for _, scope := range scopes {
			t.Run(role.String()+" asks "+scope.String(), func(t *testing.T) {
				world := authenticationtest.NewWorld(t, testTime)
				tokens := memauth.NewAPITokenRepository()
				foundUser := world.Member(t, "alice@example.com", role, false)
				cmd, err := issuetoken.NewCommand(foundUser.ID().String(), "ci-bot", []string{"read", scope.String()}, testTime, apitokenvo.NoDuration(), askerOf(role))
				require.NoError(t, err)

				_, err = newHandler(world, tokens).Execute(context.Background(), cmd)

				saved, _, listErr := memauth.NewAPITokenFinder(tokens).ListOfUser(context.Background(), foundUser.ID(), 50, 0)
				require.NoError(t, listErr)
				if slices.Contains(granted[role.String()], scope.String()) {
					require.NoError(t, err)
					assert.Len(t, saved, 1)
					return
				}
				require.ErrorIs(t, err, apitokenvo.ErrScopeNotGrantable)
				assert.Equal(t, apperr.Forbidden, apperr.Of(err))
				assert.Contains(t, err.Error(), scope.String())
				assert.Contains(t, err.Error(), role.String())
				assert.Empty(t, saved, "a refused request must not leave a token behind")
			})
		}
	}
}

func days(count int) apitokenvo.Duration {
	duration, err := apitokenvo.NewDuration(count)
	if err != nil {
		panic(err)
	}
	return duration
}

func askerOf(role uservo.Role) issuetoken.Asker {
	asker, err := issuetoken.NewAsker(role.Permissions().Strings(), time.Time{})
	if err != nil {
		panic(err)
	}
	return asker
}

func adminAsker() issuetoken.Asker { return askerOf(uservo.RoleAdmin) }

func askerWith(permissions []string, endsAt time.Time) issuetoken.Asker {
	asker, err := issuetoken.NewAsker(permissions, endsAt)
	if err != nil {
		panic(err)
	}
	return asker
}

func TestExecuteGivesAtMostWhatTheAskerHas(t *testing.T) {
	world := authenticationtest.NewWorld(t, testTime)
	tokens := memauth.NewAPITokenRepository()
	foundUser := world.Member(t, "alice@example.com", uservo.RoleAdmin, false)
	adminToken := askerWith(apitokenvo.ScopeAdmin.Gives().Strings(), time.Time{})

	for _, scope := range []string{"ingest", "project_sync"} {
		cmd, err := issuetoken.NewCommand(foundUser.ID().String(), "child", []string{scope}, testTime, apitokenvo.NoDuration(), adminToken)
		require.NoError(t, err)

		_, err = newHandler(world, tokens).Execute(context.Background(), cmd)

		require.ErrorIs(t, err, apitokenvo.ErrScopeNotGrantable, scope)
		assert.Equal(t, apperr.Forbidden, apperr.Of(err))
	}
	saved, _, err := memauth.NewAPITokenFinder(tokens).ListOfUser(context.Background(), foundUser.ID(), 50, 0)
	require.NoError(t, err)
	assert.Empty(t, saved)

	cmd, err := issuetoken.NewCommand(foundUser.ID().String(), "child", []string{"read", "admin"}, testTime, apitokenvo.NoDuration(), adminToken)
	require.NoError(t, err)
	_, err = newHandler(world, tokens).Execute(context.Background(), cmd)
	require.NoError(t, err)
}

func TestExecuteGivesNoLongerLifeThanTheAskerHas(t *testing.T) {
	world := authenticationtest.NewWorld(t, testTime)
	foundUser := world.Member(t, "alice@example.com", uservo.RoleAdmin, false)
	endsAt := testTime.Add(48 * time.Hour)
	asker := askerWith(uservo.RoleAdmin.Permissions().Strings(), endsAt)

	tests := []struct {
		name     string
		duration apitokenvo.Duration
		allowed  bool
	}{
		{name: "no end", duration: apitokenvo.NoDuration()},
		{name: "a later end", duration: days(3)},
		{name: "the same end", duration: days(2), allowed: true},
		{name: "an earlier end", duration: days(1), allowed: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			tokens := memauth.NewAPITokenRepository()
			cmd, err := issuetoken.NewCommand(foundUser.ID().String(), "child", []string{"read"}, testTime, testCase.duration, asker)
			require.NoError(t, err)

			_, err = newHandler(world, tokens).Execute(context.Background(), cmd)

			if testCase.allowed {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, apitokenvo.ErrOutlastsItsIssuer)
			assert.Equal(t, apperr.Forbidden, apperr.Of(err))
			saved, _, listErr := memauth.NewAPITokenFinder(tokens).ListOfUser(context.Background(), foundUser.ID(), 50, 0)
			require.NoError(t, listErr)
			assert.Empty(t, saved)
		})
	}
}

func TestNewAskerRefusesAPermissionThatDoesNotExist(t *testing.T) {
	_, err := issuetoken.NewAsker([]string{"root"}, time.Time{})

	require.ErrorIs(t, err, issuetoken.ErrInvalidCommand)
}
