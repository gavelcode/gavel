package listtokens_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/listmytokens"
	"github.com/usegavel/gavel/core/authentication/application/listtokens"
	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/apitoken"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

var testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

type setup struct {
	world   authenticationtest.World
	tokens  *memauth.APITokenRepository
	member  user.User
	handler *listtokens.Handler
}

func newSetup(t *testing.T) *setup {
	t.Helper()
	world := authenticationtest.NewWorld(t, testTime)
	tokens := memauth.NewAPITokenRepository()
	lister := listmytokens.NewHandler(memauth.NewAPITokenFinder(tokens))
	return &setup{
		world: world, tokens: tokens, member: world.Member(t, "member@acme.com", uservo.RoleMaintainer, false),
		handler: listtokens.NewHandler(world.Members, lister),
	}
}

func (s *setup) issue(t *testing.T, owner user.User, secret string) apitoken.APIToken {
	t.Helper()
	token, err := apitoken.NewAPIToken(authenticationtest.APITokenSecret(t, secret), owner.TenantID(), owner.ID(),
		authenticationtest.APITokenName(t, "ci-bot"), apitokenvo.Scopes{apitokenvo.ScopeIngest}, testTime, time.Time{})
	require.NoError(t, err)
	token.ClearEvents()
	require.NoError(t, s.tokens.Save(context.Background(), token))
	return token
}

const (
	secretA = "gav_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	secretB = "gav_BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"
)

func TestExecuteListsTheTokensOfAPersonOfTheOrganization(t *testing.T) {
	world := newSetup(t)
	issued := world.issue(t, world.member, secretA)
	query, err := listtokens.NewQuery(world.world.Tenant.ID().String(), world.member.ID().String(), testTime.Add(time.Hour), 10, 0)
	require.NoError(t, err)

	result, err := world.handler.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, 1, result.Total)
	require.Len(t, result.Tokens, 1)
	assert.Equal(t, issued.ID().String(), result.Tokens[0].ID)
	assert.Equal(t, []string{"ingest"}, result.Tokens[0].Scopes)
}

func TestExecuteDoesNotFindTheTokensOfSomeoneFromAnotherOrganizationOrNoOne(t *testing.T) {
	world := newSetup(t)
	world.issue(t, world.member, secretB)
	for _, ids := range [][2]string{
		{"4f0c1f0e-2d6e-4a55-9f0e-7d6f1a1b2c3d", world.member.ID().String()},
		{world.world.Tenant.ID().String(), "4f0c1f0e-2d6e-4a55-9f0e-7d6f1a1b2c3d"},
	} {
		query, err := listtokens.NewQuery(ids[0], ids[1], testTime, 10, 0)
		require.NoError(t, err)

		_, err = world.handler.Execute(context.Background(), query)

		require.ErrorIs(t, err, members.ErrMemberNotFound, ids)
	}
}

func TestNewQueryRefusesWhatCannotIdentifyOrPage(t *testing.T) {
	good := "4f0c1f0e-2d6e-4a55-9f0e-7d6f1a1b2c3d"
	for _, args := range []struct {
		tenant, user  string
		limit, offset int
	}{{"", good, 10, 0}, {"x", good, 10, 0}, {good, "", 10, 0}, {good, "x", 10, 0}, {good, good, 0, 0}, {good, good, 10, -1}} {
		_, err := listtokens.NewQuery(args.tenant, args.user, testTime, args.limit, args.offset)
		require.ErrorIs(t, err, listtokens.ErrInvalidQuery, args)
	}
	_, err := listtokens.NewQuery(good, good, time.Time{}, 10, 0)
	require.ErrorIs(t, err, listtokens.ErrInvalidQuery)
}

func TestNewHandlerPanicsOnNilCollaborators(t *testing.T) {
	world := newSetup(t)
	lister := listmytokens.NewHandler(memauth.NewAPITokenFinder(world.tokens))
	assert.Panics(t, func() { listtokens.NewHandler(nil, lister) })
	assert.Panics(t, func() { listtokens.NewHandler(world.world.Members, nil) })
}
