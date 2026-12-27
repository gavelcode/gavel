package api_test

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/resolveprincipal"
	authenticationtest "github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/apitoken"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/session"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	sessionvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	authapi "github.com/usegavel/gavel/core/authentication/userinterface/api"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
)

const (
	principalSession = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	principalSecret  = "gav_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
)

type principalSetup struct {
	at       time.Time
	alice    user.User
	sessions *memauth.SessionRepository
	tokens   *memauth.APITokenRepository
	resolver *authapi.PrincipalResolver
}

func newPrincipalSetup(t *testing.T, mustChangePassword bool) principalSetup {
	t.Helper()
	occurredAt := time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)
	world := authenticationtest.NewWorld(t, occurredAt)
	sessions, tokens := memauth.NewSessionRepository(), memauth.NewAPITokenRepository()
	alice := world.Member(t, "alice@example.com", uservo.RoleMaintainer, mustChangePassword)
	return principalSetup{
		at: occurredAt, alice: alice, sessions: sessions, tokens: tokens,
		resolver: authapi.NewPrincipalResolver(resolveprincipal.NewHandler(world.Members, world.Credentials, sessions, tokens, slog.New(slog.DiscardHandler))),
	}
}

func TestPrincipalResolverTurnsASessionIntoAPrincipalOfThePerson(t *testing.T) {
	setup := newPrincipalSetup(t, true)
	token, err := sessionvo.NewToken(principalSession)
	require.NoError(t, err)
	sess, err := session.NewSession(token, setup.alice.ID(), setup.at, setup.at.Add(time.Hour), setup.at)
	require.NoError(t, err)
	require.NoError(t, setup.sessions.Save(context.Background(), sess))

	principal, err := setup.resolver.Resolve(context.Background(), principalSession, "", setup.at.Add(time.Minute))

	require.NoError(t, err)
	assert.Equal(t, auth.Principal{
		UserID:             setup.alice.ID().String(),
		TenantID:           setup.alice.TenantID().String(),
		Email:              "alice@example.com",
		DisplayName:        "Alice",
		Role:               "maintainer",
		MustChangePassword: true,
		Permissions:        []string{"view_results", "read_for_judging", "submit_results", "manage_own_credentials"},
	}, principal)
}

func TestPrincipalResolverKeepsWhatLimitsAnAPIToken(t *testing.T) {
	setup := newPrincipalSetup(t, false)
	secret, err := apitokenvo.NewSecret(principalSecret)
	require.NoError(t, err)
	token, err := apitoken.NewAPIToken(secret, setup.alice.TenantID(), setup.alice.ID(), authenticationtest.APITokenName(t, "ci-bot"), apitokenvo.Scopes{apitokenvo.ScopeRead}, setup.at, setup.at.Add(time.Hour))
	require.NoError(t, err)
	require.NoError(t, setup.tokens.Save(context.Background(), token))

	principal, err := setup.resolver.Resolve(context.Background(), "", principalSecret, setup.at.Add(time.Minute))

	require.NoError(t, err)
	assert.Equal(t, auth.Principal{
		UserID:         setup.alice.ID().String(),
		TenantID:       setup.alice.TenantID().String(),
		Email:          "alice@example.com",
		DisplayName:    "Alice",
		Role:           "maintainer",
		ViaAPIToken:    true,
		APITokenEndsAt: setup.at.Add(time.Hour),
		APITokenID:     token.ID().String(),
		Permissions:    []string{"view_results", "read_for_judging"},
		WhyNot: map[string]string{
			"submit_results":         "it needs the ingest scope",
			"sync_projects":          "it needs the project_sync scope",
			"administer_projects":    "it needs the admin scope",
			"manage_people":          "it needs the admin scope",
			"manage_own_credentials": "it needs the admin scope",
		},
	}, principal)
}

func TestPrincipalResolverRefusesUnknownCredentials(t *testing.T) {
	resolver := authapi.NewPrincipalResolver(resolveprincipal.NewHandler(authenticationtest.Members(memorg.NewTenantRepository(), memorg.NewUserRepository()), memauth.NewPasswordCredentialRepository(), memauth.NewSessionRepository(), memauth.NewAPITokenRepository(), slog.New(slog.DiscardHandler)))

	_, err := resolver.Resolve(context.Background(), principalSession, "", time.Now())

	require.Error(t, err)
}

func TestNewPrincipalResolverPanicsOnNilHandler(t *testing.T) {
	assert.Panics(t, func() { authapi.NewPrincipalResolver(nil) })
}
