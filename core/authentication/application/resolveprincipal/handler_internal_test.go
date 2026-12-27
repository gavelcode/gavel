package resolveprincipal

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/apitoken"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/session"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	sessionvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	organizationtest "github.com/usegavel/gavel/core/organization/organizationtest"
)

var internalTestTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

func TestNewHandlerPanicsOnNilMembers(t *testing.T) {
	assert.Panics(t, func() {
		NewHandler(nil, &stubCredentials{}, &stubSessionRepo{}, &stubTokenRepo{}, quiet())
	})
}

func TestNewHandlerPanicsOnNilCredentials(t *testing.T) {
	assert.Panics(t, func() {
		NewHandler(&stubMembers{}, nil, &stubSessionRepo{}, &stubTokenRepo{}, quiet())
	})
}

func TestNewHandlerPanicsOnNilSessions(t *testing.T) {
	assert.Panics(t, func() {
		NewHandler(&stubMembers{}, &stubCredentials{}, nil, &stubTokenRepo{}, quiet())
	})
}

func TestNewHandlerPanicsOnNilTokens(t *testing.T) {
	assert.Panics(t, func() {
		NewHandler(&stubMembers{}, &stubCredentials{}, &stubSessionRepo{}, nil, quiet())
	})
}

func TestResolveBearerReturnsErrorOnTokenRepoInfraFailure(t *testing.T) {
	handler := NewHandler(
		&stubMembers{},
		&stubCredentials{},
		&stubSessionRepo{},
		&stubTokenRepo{byHashErr: errors.New("db broken")},
		quiet(),
	)
	q := Query{bearerToken: "gav_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", occurredAt: internalTestTime}
	_, err := handler.Execute(context.Background(), q)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "find token")
}

func TestResolveBearerReturnsErrorOnUserRepoInfraFailure(t *testing.T) {
	secret := authenticationtest.APITokenSecret(t, "gav_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")
	hash := apitokenvo.HashSecret(secret)
	tenantID := tenant.NewTenantID(uuid.New())
	userID := uservo.NewUserID(uuid.New())
	tokenID := apitokenvo.NewAPITokenID(uuid.New())
	scopes := apitokenvo.Scopes{apitokenvo.ScopeRead}
	expiresAt := internalTestTime.Add(24 * time.Hour)

	tok, err := apitoken.ReconstituteAPIToken(tokenID, tenantID, userID, "ci-bot", hash, "gav_AAAA", scopes, internalTestTime, expiresAt, time.Time{}, false, 1)
	require.NoError(t, err)

	handler := NewHandler(
		&stubMembers{err: errors.New("db broken")},
		&stubCredentials{},
		&stubSessionRepo{},
		&stubTokenRepo{token: tok},
		quiet(),
	)
	q := Query{bearerToken: "gav_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", occurredAt: internalTestTime.Add(time.Minute)}
	_, err = handler.Execute(context.Background(), q)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "find member")
}

func TestResolveBearerRejectsInactiveUser(t *testing.T) {
	secret := authenticationtest.APITokenSecret(t, "gav_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")
	hash := apitokenvo.HashSecret(secret)
	tenantID := tenant.NewTenantID(uuid.New())
	userID := uservo.NewUserID(uuid.New())
	tokenID := apitokenvo.NewAPITokenID(uuid.New())
	scopes := apitokenvo.Scopes{apitokenvo.ScopeRead}
	expiresAt := internalTestTime.Add(24 * time.Hour)

	tok, err := apitoken.ReconstituteAPIToken(tokenID, tenantID, userID, "ci-bot", hash, "gav_AAAA", scopes, internalTestTime, expiresAt, time.Time{}, false, 1)
	require.NoError(t, err)

	foundUser := seedInternalUser(t, tenantID, true)
	require.NoError(t, foundUser.Deactivate(organizationtest.OtherAdministrators(t, 1), internalTestTime.Add(time.Minute)))
	foundUser.ClearEvents()

	handler := NewHandler(
		&stubMembers{member: memberOf(foundUser)},
		&stubCredentials{},
		&stubSessionRepo{},
		&stubTokenRepo{token: tok},
		quiet(),
	)
	q := Query{bearerToken: "gav_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", occurredAt: internalTestTime.Add(2 * time.Minute)}
	_, err = handler.Execute(context.Background(), q)
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrUnauthenticated)
}

func TestResolveCookieReturnsErrorOnSessionRepoInfraFailure(t *testing.T) {
	handler := NewHandler(
		&stubMembers{},
		&stubCredentials{},
		&stubSessionRepo{byHashErr: errors.New("db broken")},
		&stubTokenRepo{},
		quiet(),
	)
	q := Query{sessionCookie: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", occurredAt: internalTestTime}
	_, err := handler.Execute(context.Background(), q)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "find session")
}

func TestResolveCookieReturnsErrorOnUserRepoInfraFailure(t *testing.T) {
	userID := uservo.NewUserID(uuid.New())
	sess := authenticationtest.NewSession(t, "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", userID, internalTestTime, internalTestTime.Add(time.Hour))
	sess.ClearEvents()

	handler := NewHandler(
		&stubMembers{err: errors.New("db broken")},
		&stubCredentials{},
		&stubSessionRepo{session: sess},
		&stubTokenRepo{},
		quiet(),
	)
	q := Query{sessionCookie: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", occurredAt: internalTestTime.Add(time.Minute)}
	_, err := handler.Execute(context.Background(), q)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "find member")
}

func seedInternalUser(t *testing.T, tenantID tenant.TenantID, active bool) user.User {
	t.Helper()
	email := organizationtest.UserEmail(t, "alice@example.com")
	foundUser, err := user.NewUser(tenantID, email, organizationtest.UserDisplayName(t, "Alice"), uservo.RoleAdmin, internalTestTime)
	require.NoError(t, err)
	foundUser.ClearEvents()
	if !active {
		require.NoError(t, foundUser.Deactivate(organizationtest.OtherAdministrators(t, 1), internalTestTime.Add(time.Minute)))
		foundUser.ClearEvents()
	}
	return foundUser
}

func memberOf(found user.User) members.Member {
	return members.Member{
		UserID: found.ID(), TenantID: found.TenantID(), Email: found.Email(),
		DisplayName: found.DisplayName(), Role: found.Role(), Admitted: found.IsActive(),
	}
}

type stubMembers struct {
	members.Members
	member members.Member
	err    error
}

func (s *stubMembers) ByID(_ context.Context, _ uservo.UserID) (members.Member, error) {
	return s.member, s.err
}

type stubSessionRepo struct {
	session   session.Session
	byHashErr error
}

func (r *stubSessionRepo) Save(_ context.Context, _ session.Session) error { return nil }
func (r *stubSessionRepo) ByTokenHash(_ context.Context, _ sessionvo.TokenHash) (session.Session, error) {
	if r.byHashErr != nil {
		return session.Session{}, r.byHashErr
	}
	return r.session, nil
}
func (r *stubSessionRepo) DeleteAllForUser(_ context.Context, _ uservo.UserID) error { return nil }
func (r *stubSessionRepo) DeleteExpired(_ context.Context, _ time.Time) (int64, error) {
	return 0, nil
}

type stubTokenRepo struct {
	token     apitoken.APIToken
	byHashErr error
}

func (r *stubTokenRepo) Save(_ context.Context, _ apitoken.APIToken) error { return nil }
func (r *stubTokenRepo) ByID(_ context.Context, _ apitokenvo.APITokenID) (apitoken.APIToken, error) {
	return r.token, nil
}
func (r *stubTokenRepo) ByTokenHash(_ context.Context, _ apitokenvo.SecretHash) (apitoken.APIToken, error) {
	if r.byHashErr != nil {
		return apitoken.APIToken{}, r.byHashErr
	}
	return r.token, nil
}

type stubCredentials struct{}

func (r *stubCredentials) Save(_ context.Context, _ passwordcredential.PasswordCredential) error {
	return nil
}
func (r *stubCredentials) ByUserID(_ context.Context, userID uservo.UserID) (passwordcredential.PasswordCredential, error) {
	hash, err := password.NewPasswordHash("$argon2id$v=19$m=65536,t=3,p=4$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g")
	if err != nil {
		return passwordcredential.PasswordCredential{}, fmt.Errorf("stub password hash: %w", err)
	}
	credential, err := passwordcredential.NewPasswordCredential(userID, hash, false, internalTestTime)
	if err != nil {
		return passwordcredential.PasswordCredential{}, fmt.Errorf("stub password credential: %w", err)
	}
	return credential, nil
}

func quiet() *slog.Logger { return slog.New(slog.DiscardHandler) }
