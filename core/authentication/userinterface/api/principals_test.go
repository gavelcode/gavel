package api_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/resolveprincipal"
	authenticationtest "github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/apitoken"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/session"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	sessionvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	authapi "github.com/usegavel/gavel/core/authentication/userinterface/api"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
	organizationtest "github.com/usegavel/gavel/core/organization/organizationtest"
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
	users, sessions, tokens := memorg.NewUserRepository(), memauth.NewSessionRepository(), memauth.NewAPITokenRepository()
	email, err := uservo.NewEmail("alice@example.com")
	require.NoError(t, err)
	hash, err := password.NewPasswordHash("$argon2id$v=19$m=65536,t=3,p=4$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g")
	require.NoError(t, err)
	alice, err := user.NewUser(tenant.NewTenantID(uuid.New()), email, organizationtest.UserDisplayName(t, "Alice"), uservo.RoleMaintainer, occurredAt)
	require.NoError(t, err)
	require.NoError(t, users.Save(context.Background(), alice))
	credentials := memauth.NewPasswordCredentialRepository()
	credential, err := passwordcredential.NewPasswordCredential(alice.ID(), hash, mustChangePassword, occurredAt)
	require.NoError(t, err)
	require.NoError(t, credentials.Save(context.Background(), credential))
	return principalSetup{
		at: occurredAt, alice: alice, sessions: sessions, tokens: tokens,
		resolver: authapi.NewPrincipalResolver(resolveprincipal.NewHandler(users, credentials, sessions, tokens)),
	}
}

func TestPrincipalResolverTurnsASessionIntoAPrincipalOfThePerson(t *testing.T) {
	setup := newPrincipalSetup(t, true)
	token, err := sessionvo.NewToken(principalSession)
	require.NoError(t, err)
	sess, err := session.NewSession(token, setup.alice.ID(), setup.at, setup.at.Add(time.Hour))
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
		UserID:      setup.alice.ID().String(),
		TenantID:    setup.alice.TenantID().String(),
		Email:       "alice@example.com",
		DisplayName: "Alice",
		Role:        "maintainer",
		ViaAPIToken: true,
		APITokenID:  token.ID().String(),
		Scopes:      []string{"read"},
	}, principal)
}

func TestPrincipalResolverRefusesUnknownCredentials(t *testing.T) {
	resolver := authapi.NewPrincipalResolver(resolveprincipal.NewHandler(memorg.NewUserRepository(), memauth.NewPasswordCredentialRepository(), memauth.NewSessionRepository(), memauth.NewAPITokenRepository()))

	_, err := resolver.Resolve(context.Background(), principalSession, "", time.Now())

	require.Error(t, err)
}

func TestNewPrincipalResolverPanicsOnNilHandler(t *testing.T) {
	assert.Panics(t, func() { authapi.NewPrincipalResolver(nil) })
}
