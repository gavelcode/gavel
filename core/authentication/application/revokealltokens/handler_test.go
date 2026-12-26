package revokealltokens_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/listmytokens"
	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/application/revokealltokens"
	"github.com/usegavel/gavel/core/authentication/application/revoketoken"
	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/apitoken"
	"github.com/usegavel/gavel/core/authentication/domain/repositories"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

var testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

var secrets = []string{
	"gav_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
	"gav_BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB",
	"gav_CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC",
	"gav_DDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDD",
}

type setup struct {
	world  authenticationtest.World
	tokens *memauth.APITokenRepository
	member user.User
}

func newSetup(t *testing.T) *setup {
	t.Helper()
	world := authenticationtest.NewWorld(t, testTime)
	return &setup{world: world, tokens: memauth.NewAPITokenRepository(), member: world.Member(t, "member@acme.com", uservo.RoleMaintainer, false)}
}

func (s *setup) handler(tokens repositories.APITokenRepository) *revokealltokens.Handler {
	return revokealltokens.NewHandler(s.world.Members, listmytokens.NewHandler(memauth.NewAPITokenFinder(s.tokens)), revoketoken.NewHandler(tokens))
}

func (s *setup) issue(t *testing.T, owner user.User, secret, name string, expires time.Time) apitoken.APIToken {
	t.Helper()
	token, err := apitoken.NewAPIToken(authenticationtest.APITokenSecret(t, secret), owner.TenantID(), owner.ID(),
		authenticationtest.APITokenName(t, name), apitokenvo.Scopes{apitokenvo.ScopeIngest}, testTime, expires)
	require.NoError(t, err)
	token.ClearEvents()
	require.NoError(t, s.tokens.Save(context.Background(), token))
	return token
}

func (s *setup) command(t *testing.T, target user.User) revokealltokens.Command {
	t.Helper()
	cmd, err := revokealltokens.NewCommand(s.world.Tenant.ID().String(), target.ID().String(), testTime.Add(time.Hour))
	require.NoError(t, err)
	return cmd
}

func TestExecuteRevokesTheTokensThatStillWorkAndSaysHowMany(t *testing.T) {
	world := newSetup(t)
	first := world.issue(t, world.member, secrets[0], "first", time.Time{})
	second := world.issue(t, world.member, secrets[1], "second", testTime.Add(48*time.Hour))
	ended := world.issue(t, world.member, secrets[2], "ended", testTime.Add(time.Minute))
	revoked := world.issue(t, world.member, secrets[3], "revoked", time.Time{})
	stored, err := world.tokens.ByID(context.Background(), revoked.ID())
	require.NoError(t, err)
	require.NoError(t, stored.Revoke(testTime))
	stored.ClearEvents()
	require.NoError(t, world.tokens.Save(context.Background(), stored))

	result, err := world.handler(world.tokens).Execute(context.Background(), world.command(t, world.member))

	require.NoError(t, err)
	assert.Equal(t, 2, result.Revoked)
	assert.Empty(t, result.NotRevoked)
	for _, token := range []apitoken.APIToken{first, second} {
		got, err := world.tokens.ByID(context.Background(), token.ID())
		require.NoError(t, err)
		assert.True(t, got.IsRevoked(), token.Name())
	}
	got, err := world.tokens.ByID(context.Background(), ended.ID())
	require.NoError(t, err)
	assert.False(t, got.IsRevoked(), "one that already ended has nothing to revoke")
}

func TestExecuteWithoutTokensRevokesNone(t *testing.T) {
	world := newSetup(t)

	result, err := world.handler(world.tokens).Execute(context.Background(), world.command(t, world.member))

	require.NoError(t, err)
	assert.Equal(t, 0, result.Revoked)
}

func TestExecuteReachesTheTokensPastTheFirstPage(t *testing.T) {
	world := newSetup(t)
	const many = 120
	for index := range many {
		secret := "gav_" + string(rune('A'+index%26)) + string(rune('a'+index/26)) + "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
		world.issue(t, world.member, secret, "token", time.Time{})
	}

	result, err := world.handler(world.tokens).Execute(context.Background(), world.command(t, world.member))

	require.NoError(t, err)
	assert.Equal(t, many, result.Revoked)
}

type flakyTokens struct {
	repositories.APITokenRepository
	failFor string
}

func (f flakyTokens) Save(ctx context.Context, token apitoken.APIToken) error {
	if token.Name() == f.failFor {
		return errors.New("the store failed on this token")
	}
	if err := f.APITokenRepository.Save(ctx, token); err != nil {
		return fmt.Errorf("save the token: %w", err)
	}
	return nil
}

func TestOneTokenThatFailsDoesNotStopTheRest(t *testing.T) {
	world := newSetup(t)
	world.issue(t, world.member, secrets[0], "first", time.Time{})
	stuck := world.issue(t, world.member, secrets[1], "stuck", time.Time{})
	last := world.issue(t, world.member, secrets[2], "last", time.Time{})

	result, err := world.handler(flakyTokens{APITokenRepository: world.tokens, failFor: "stuck"}).Execute(context.Background(), world.command(t, world.member))

	require.ErrorIs(t, err, revokealltokens.ErrSomeNotRevoked)
	assert.Equal(t, 2, result.Revoked)
	require.Len(t, result.NotRevoked, 1)
	assert.Equal(t, stuck.ID().String(), result.NotRevoked[0].TokenID)
	assert.Equal(t, "stuck", result.NotRevoked[0].Name)
	got, err := world.tokens.ByID(context.Background(), last.ID())
	require.NoError(t, err)
	assert.True(t, got.IsRevoked())
}

func TestExecuteDoesNotFindTheTokensOfSomeoneFromAnotherOrganization(t *testing.T) {
	world := newSetup(t)
	token := world.issue(t, world.member, secrets[0], "first", time.Time{})
	cmd, err := revokealltokens.NewCommand("4f0c1f0e-2d6e-4a55-9f0e-7d6f1a1b2c3d", world.member.ID().String(), testTime)
	require.NoError(t, err)

	_, err = world.handler(world.tokens).Execute(context.Background(), cmd)

	require.ErrorIs(t, err, members.ErrMemberNotFound)
	got, err := world.tokens.ByID(context.Background(), token.ID())
	require.NoError(t, err)
	assert.False(t, got.IsRevoked())
}

func TestNewCommandRefusesWhatCannotIdentify(t *testing.T) {
	good := "4f0c1f0e-2d6e-4a55-9f0e-7d6f1a1b2c3d"
	for _, ids := range [][2]string{{"", good}, {"x", good}, {good, ""}, {good, "x"}} {
		_, err := revokealltokens.NewCommand(ids[0], ids[1], testTime)
		require.ErrorIs(t, err, revokealltokens.ErrInvalidCommand, ids)
	}
	_, err := revokealltokens.NewCommand(good, good, time.Time{})
	require.ErrorIs(t, err, revokealltokens.ErrInvalidCommand)
}

func TestNewHandlerPanicsOnNilCollaborators(t *testing.T) {
	world := newSetup(t)
	lister := listmytokens.NewHandler(memauth.NewAPITokenFinder(world.tokens))
	revoker := revoketoken.NewHandler(world.tokens)
	assert.Panics(t, func() { revokealltokens.NewHandler(nil, lister, revoker) })
	assert.Panics(t, func() { revokealltokens.NewHandler(world.world.Members, nil, revoker) })
	assert.Panics(t, func() { revokealltokens.NewHandler(world.world.Members, lister, nil) })
}
