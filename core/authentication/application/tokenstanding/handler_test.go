package tokenstanding_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/listmytokens"
	"github.com/usegavel/gavel/core/authentication/application/tokenstanding"
	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/apitoken"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

var testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

type scene struct {
	world   authenticationtest.World
	secrets *memauth.FakeSecretGenerator
	tokens  *memauth.APITokenRepository
	handler *tokenstanding.Handler
}

func newScene(t *testing.T) scene {
	t.Helper()
	world := authenticationtest.NewWorld(t, testTime)
	tokens := memauth.NewAPITokenRepository()
	handler := tokenstanding.NewHandler(world.Members, world.Credentials, tokens, listmytokens.NewHandler(memauth.NewAPITokenFinder(tokens)))
	return scene{world: world, secrets: memauth.NewFakeSecretGenerator(), tokens: tokens, handler: handler}
}

func (stage scene) token(t *testing.T, owner uservo.UserID, name string, endsAt time.Time) apitoken.APIToken {
	t.Helper()
	random, err := stage.secrets.NewRandomSecret()
	require.NoError(t, err)
	secret, err := apitokenvo.NewSecretFromRandom(random)
	require.NoError(t, err)
	created, err := apitoken.NewAPIToken(secret, stage.world.Tenant.ID(), owner, authenticationtest.APITokenName(t, name), apitokenvo.Scopes{apitokenvo.ScopeRead}, testTime.Add(-24*time.Hour), endsAt)
	require.NoError(t, err)
	created.ClearEvents()
	require.NoError(t, stage.tokens.Save(context.Background(), created))
	return created
}

func (stage scene) ask(t *testing.T, owner uservo.UserID, at time.Time) tokenstanding.Result {
	t.Helper()
	query, err := tokenstanding.NewQuery(owner.String(), at)
	require.NoError(t, err)
	result, err := stage.handler.Execute(context.Background(), query)
	require.NoError(t, err)
	return result
}

func names(tokens []listmytokens.TokenSummary) []string {
	out := make([]string, 0, len(tokens))
	for _, token := range tokens {
		out = append(out, token.Name)
	}
	return out
}

func TestExecuteSaysWhichTokensWorkAndWhichAreOnHoldWhileThePasswordIsTemporary(t *testing.T) {
	for name, mustChange := range map[string]bool{"settled password": false, "temporary password": true} {
		t.Run(name, func(t *testing.T) {
			scene := newScene(t)
			owner := scene.world.Member(t, "alice@example.com", uservo.RoleAdmin, mustChange)
			scene.token(t, owner.ID(), "forever", time.Time{})
			scene.token(t, owner.ID(), "later", testTime.Add(time.Hour))
			scene.token(t, owner.ID(), "ended", testTime.Add(-time.Hour+time.Minute))

			result := scene.ask(t, owner.ID(), testTime.Add(time.Hour+time.Minute))

			if mustChange {
				assert.Empty(t, result.Working)
				assert.ElementsMatch(t, []string{"forever"}, names(result.OnHold))
				return
			}
			assert.ElementsMatch(t, []string{"forever"}, names(result.Working))
			assert.Empty(t, result.OnHold)
		})
	}
}

func TestExecuteDoesNotCountARevokedToken(t *testing.T) {
	scene := newScene(t)
	owner := scene.world.Member(t, "alice@example.com", uservo.RoleAdmin, false)
	created := scene.token(t, owner.ID(), "revoked", time.Time{})
	revoked, err := scene.tokens.ByID(context.Background(), created.ID())
	require.NoError(t, err)
	require.NoError(t, revoked.Revoke(testTime))
	require.NoError(t, scene.tokens.Save(context.Background(), revoked))

	result := scene.ask(t, owner.ID(), testTime.Add(time.Minute))

	assert.Empty(t, result.Working)
	assert.Empty(t, result.OnHold)
}

func TestExecuteSaysARefusedTokenWhenThePersonIsNotAdmitted(t *testing.T) {
	scene := newScene(t)
	owner := scene.world.Member(t, "alice@example.com", uservo.RoleAdmin, false)
	scene.token(t, owner.ID(), "forever", time.Time{})
	scene.world.Deactivate(t, owner)

	result := scene.ask(t, owner.ID(), testTime.Add(time.Minute))

	assert.Empty(t, result.Working)
	assert.Empty(t, result.OnHold)
	assert.Equal(t, []string{"forever"}, names(result.Refused))
}

func TestExecuteDoesNotCallRefusedATokenThatEndedOrWasRevoked(t *testing.T) {
	scene := newScene(t)
	owner := scene.world.Member(t, "alice@example.com", uservo.RoleAdmin, false)
	scene.token(t, owner.ID(), "ended", testTime.Add(time.Minute))
	created := scene.token(t, owner.ID(), "revoked", time.Time{})
	revoked, err := scene.tokens.ByID(context.Background(), created.ID())
	require.NoError(t, err)
	require.NoError(t, revoked.Revoke(testTime))
	require.NoError(t, scene.tokens.Save(context.Background(), revoked))
	scene.world.Deactivate(t, owner)

	result := scene.ask(t, owner.ID(), testTime.Add(time.Hour))

	assert.Empty(t, result.Refused)
}

func TestExecuteReadsEveryPageOfTokens(t *testing.T) {
	scene := newScene(t)
	owner := scene.world.Member(t, "alice@example.com", uservo.RoleAdmin, false)
	for index := range 120 {
		scene.token(t, owner.ID(), "t"+string(rune('a'+index%26))+string(rune('a'+index/26)), time.Time{})
	}

	result := scene.ask(t, owner.ID(), testTime.Add(time.Minute))

	assert.Len(t, result.Working, 120)
}

func TestNewQueryRefusesWhatIsNotAPerson(t *testing.T) {
	_, err := tokenstanding.NewQuery("not-an-id", testTime)
	require.ErrorIs(t, err, tokenstanding.ErrInvalidQuery)
	_, err = tokenstanding.NewQuery(uuid.NewString(), time.Time{})
	require.ErrorIs(t, err, tokenstanding.ErrInvalidQuery)
}

func TestNewHandlerPanicsOnNilCollaborators(t *testing.T) {
	scene := newScene(t)
	lister := listmytokens.NewHandler(memauth.NewAPITokenFinder(scene.tokens))
	assert.Panics(t, func() { tokenstanding.NewHandler(nil, scene.world.Credentials, scene.tokens, lister) })
	assert.Panics(t, func() { tokenstanding.NewHandler(scene.world.Members, nil, scene.tokens, lister) })
	assert.Panics(t, func() { tokenstanding.NewHandler(scene.world.Members, scene.world.Credentials, nil, lister) })
	assert.Panics(t, func() { tokenstanding.NewHandler(scene.world.Members, scene.world.Credentials, scene.tokens, nil) })
}

func TestExecuteSaysWhatTheTokensOfThePersonAreWaitingFor(t *testing.T) {
	cases := map[string]struct {
		prepare func(t *testing.T, world authenticationtest.World, owner user.User)
		want    tokenstanding.Missing
	}{
		"nothing": {
			prepare: func(*testing.T, authenticationtest.World, user.User) {},
		},
		"the person is not active": {
			prepare: func(t *testing.T, world authenticationtest.World, owner user.User) {
				t.Helper()
				world.Deactivate(t, owner)
			},
			want: tokenstanding.Missing{PersonNotActive: true},
		},
		"the organization is not active": {
			prepare: func(t *testing.T, world authenticationtest.World, _ user.User) {
				t.Helper()
				world.Suspend(t)
			},
			want: tokenstanding.Missing{OrganizationNotActive: true},
		},
	}
	for name, scenario := range cases {
		t.Run(name, func(t *testing.T) {
			scene := newScene(t)
			owner := scene.world.Member(t, "alice@example.com", uservo.RoleAdmin, false)
			scenario.prepare(t, scene.world, owner)

			result := scene.ask(t, owner.ID(), testTime.Add(time.Minute))

			assert.Equal(t, scenario.want, result.Missing)
		})
	}
}

func TestExecuteSaysThatThePasswordIsWhatTheTokensWaitFor(t *testing.T) {
	scene := newScene(t)
	owner := scene.world.Member(t, "alice@example.com", uservo.RoleAdmin, true)
	scene.world.Suspend(t)

	result := scene.ask(t, owner.ID(), testTime.Add(time.Minute))

	assert.Equal(t, tokenstanding.Missing{OrganizationNotActive: true, PasswordToChange: true}, result.Missing)
}
