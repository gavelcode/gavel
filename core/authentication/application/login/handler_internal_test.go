package login

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/session"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	sessionvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/organization/organizationtest"
)

var internalTestTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

func TestNewHandlerPanicsOnNilTenants(t *testing.T) {
	assert.Panics(t, func() {
		NewHandler(nil, &stubUserRepo{}, &stubCredentials{}, &stubSessionRepo{}, &stubHasher{}, &stubSecrets{})
	})
}

func TestNewHandlerPanicsOnNilUsers(t *testing.T) {
	assert.Panics(t, func() {
		NewHandler(&stubTenantRepo{}, nil, &stubCredentials{}, &stubSessionRepo{}, &stubHasher{}, &stubSecrets{})
	})
}

func TestNewHandlerPanicsOnNilCredentials(t *testing.T) {
	assert.Panics(t, func() {
		NewHandler(&stubTenantRepo{}, &stubUserRepo{}, nil, &stubSessionRepo{}, &stubHasher{}, &stubSecrets{})
	})
}

func TestNewHandlerPanicsOnNilSessions(t *testing.T) {
	assert.Panics(t, func() {
		NewHandler(&stubTenantRepo{}, &stubUserRepo{}, &stubCredentials{}, nil, &stubHasher{}, &stubSecrets{})
	})
}

func TestNewHandlerPanicsOnNilHasher(t *testing.T) {
	assert.Panics(t, func() {
		NewHandler(&stubTenantRepo{}, &stubUserRepo{}, &stubCredentials{}, &stubSessionRepo{}, nil, &stubSecrets{})
	})
}

func TestNewHandlerPanicsOnNilSecrets(t *testing.T) {
	assert.Panics(t, func() {
		NewHandler(&stubTenantRepo{}, &stubUserRepo{}, &stubCredentials{}, &stubSessionRepo{}, &stubHasher{}, nil)
	})
}

func TestExecuteReturnsErrInvalidCredentialsOnBadSlug(t *testing.T) {
	tn := seedInternalTenant(t)
	u := seedInternalUser(t, tn.ID())
	handler := NewHandler(
		&stubTenantRepo{tenant: tn},
		&stubUserRepo{user: u},
		&stubCredentials{credential: seedInternalCredential(t)},
		&stubSessionRepo{},
		&stubHasher{verifyOK: true},
		&stubSecrets{},
	)
	cmd := Command{tenantSlug: "INVALID SLUG!", email: "alice@example.com", plainPassword: "hunter22", occurredAt: internalTestTime, sessionTTL: time.Hour}
	_, err := handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrInvalidCredentials)
}

func TestExecuteReturnsErrInvalidCredentialsOnBadEmail(t *testing.T) {
	tn := seedInternalTenant(t)
	u := seedInternalUser(t, tn.ID())
	handler := NewHandler(
		&stubTenantRepo{tenant: tn},
		&stubUserRepo{user: u},
		&stubCredentials{credential: seedInternalCredential(t)},
		&stubSessionRepo{},
		&stubHasher{verifyOK: true},
		&stubSecrets{},
	)
	cmd := Command{tenantSlug: "acme", email: "not-an-email", plainPassword: "hunter22", occurredAt: internalTestTime, sessionTTL: time.Hour}
	_, err := handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrInvalidCredentials)
}

func TestExecuteReturnsErrorOnTenantRepoInfraFailure(t *testing.T) {
	handler := NewHandler(
		&stubTenantRepo{err: errors.New("db broken")},
		&stubUserRepo{},
		&stubCredentials{credential: seedInternalCredential(t)},
		&stubSessionRepo{},
		&stubHasher{},
		&stubSecrets{},
	)
	cmd := Command{tenantSlug: "acme", email: "alice@example.com", plainPassword: "hunter22", occurredAt: internalTestTime, sessionTTL: time.Hour}
	_, err := handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "find tenant")
}

func TestExecuteReturnsErrorOnUserRepoInfraFailure(t *testing.T) {
	tn := seedInternalTenant(t)
	handler := NewHandler(
		&stubTenantRepo{tenant: tn},
		&stubUserRepo{err: errors.New("db broken")},
		&stubCredentials{credential: seedInternalCredential(t)},
		&stubSessionRepo{},
		&stubHasher{},
		&stubSecrets{},
	)
	cmd := Command{tenantSlug: "acme", email: "alice@example.com", plainPassword: "hunter22", occurredAt: internalTestTime, sessionTTL: time.Hour}
	_, err := handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "find user")
}

func TestExecuteReturnsErrorOnHasherVerifyFailure(t *testing.T) {
	tn := seedInternalTenant(t)
	u := seedInternalUser(t, tn.ID())
	handler := NewHandler(
		&stubTenantRepo{tenant: tn},
		&stubUserRepo{user: u},
		&stubCredentials{credential: seedInternalCredential(t)},
		&stubSessionRepo{},
		&stubHasher{verifyErr: errors.New("hasher broken")},
		&stubSecrets{},
	)
	cmd := Command{tenantSlug: "acme", email: "alice@example.com", plainPassword: "hunter22", occurredAt: internalTestTime, sessionTTL: time.Hour}
	_, err := handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "verify password")
}

func TestExecuteReturnsErrorOnSecretGeneratorFailure(t *testing.T) {
	tn := seedInternalTenant(t)
	u := seedInternalUser(t, tn.ID())
	handler := NewHandler(
		&stubTenantRepo{tenant: tn},
		&stubUserRepo{user: u},
		&stubCredentials{credential: seedInternalCredential(t)},
		&stubSessionRepo{},
		&stubHasher{verifyOK: true},
		&stubSecrets{tokenErr: errors.New("entropy depleted")},
	)
	cmd := Command{tenantSlug: "acme", email: "alice@example.com", plainPassword: "hunter22", occurredAt: internalTestTime, sessionTTL: time.Hour}
	_, err := handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "generate session token")
}

func TestExecuteReturnsErrorOnSessionSaveFailure(t *testing.T) {
	tn := seedInternalTenant(t)
	u := seedInternalUser(t, tn.ID())
	tok, _ := sessionvo.NewToken("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")
	handler := NewHandler(
		&stubTenantRepo{tenant: tn},
		&stubUserRepo{user: u},
		&stubCredentials{credential: seedInternalCredential(t)},
		&stubSessionRepo{saveErr: errors.New("save broken")},
		&stubHasher{verifyOK: true},
		&stubSecrets{token: tok},
	)
	cmd := Command{tenantSlug: "acme", email: "alice@example.com", plainPassword: "hunter22", occurredAt: internalTestTime, sessionTTL: time.Hour}
	_, err := handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "save session")
}

func TestExecuteReturnsErrorOnNewSessionFailure(t *testing.T) {
	tn := seedInternalTenant(t)
	u := seedInternalUser(t, tn.ID())
	tok, _ := sessionvo.NewToken("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")
	handler := NewHandler(
		&stubTenantRepo{tenant: tn},
		&stubUserRepo{user: u},
		&stubCredentials{credential: seedInternalCredential(t)},
		&stubSessionRepo{},
		&stubHasher{verifyOK: true},
		&stubSecrets{token: tok},
	)
	cmd := Command{tenantSlug: "acme", email: "alice@example.com", plainPassword: "hunter22", occurredAt: time.Time{}, sessionTTL: time.Hour}
	_, err := handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "new session")
}

func seedInternalTenant(t *testing.T) tenant.Tenant {
	t.Helper()
	slug, err := tenantvo.NewSlug("acme")
	require.NoError(t, err)
	tn, err := tenant.NewTenant(slug, organizationtest.TenantDisplayName(t, "Acme"), internalTestTime)
	require.NoError(t, err)
	tn.ClearEvents()
	return tn
}

func seedInternalUser(t *testing.T, tenantID tenantvo.TenantID) user.User {
	t.Helper()
	email, _ := uservo.NewEmail("alice@example.com")
	u, err := user.NewUser(tenantID, email, organizationtest.UserDisplayName(t, "Alice"), uservo.RoleAdmin, internalTestTime)
	require.NoError(t, err)
	u.ClearEvents()
	return u
}

func seedInternalCredential(t *testing.T) passwordcredential.PasswordCredential {
	t.Helper()
	hash, err := password.NewPasswordHash("$argon2id$v=19$m=65536,t=3,p=4$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g")
	require.NoError(t, err)
	c, err := passwordcredential.NewPasswordCredential(uservo.NewUserID(uuid.New()), hash, false, internalTestTime)
	require.NoError(t, err)
	return c
}

type stubCredentials struct {
	credential passwordcredential.PasswordCredential
}

func (r *stubCredentials) Save(_ context.Context, _ passwordcredential.PasswordCredential) error {
	return nil
}
func (r *stubCredentials) ByUserID(_ context.Context, _ uservo.UserID) (passwordcredential.PasswordCredential, error) {
	return r.credential, nil
}

type stubTenantRepo struct {
	tenant tenant.Tenant
	err    error
}

func (r *stubTenantRepo) Save(_ context.Context, _ tenant.Tenant) error { return nil }
func (r *stubTenantRepo) ByID(_ context.Context, _ tenantvo.TenantID) (tenant.Tenant, error) {
	return r.tenant, r.err
}
func (r *stubTenantRepo) BySlug(_ context.Context, _ tenantvo.Slug) (tenant.Tenant, error) {
	if r.err != nil {
		return tenant.Tenant{}, r.err
	}
	return r.tenant, nil
}

type stubUserRepo struct {
	user user.User
	err  error
}

func (r *stubUserRepo) Save(_ context.Context, _ user.User) error { return nil }
func (r *stubUserRepo) ByID(_ context.Context, _ uservo.UserID) (user.User, error) {
	return r.user, r.err
}
func (r *stubUserRepo) ByEmail(_ context.Context, _ tenantvo.TenantID, _ uservo.Email) (user.User, error) {
	if r.err != nil {
		return user.User{}, r.err
	}
	return r.user, nil
}
func (r *stubUserRepo) CountByTenant(_ context.Context, _ tenantvo.TenantID) (int, error) {
	return 0, nil
}

type stubSessionRepo struct {
	saveErr error
}

func (r *stubSessionRepo) Save(_ context.Context, _ session.Session) error { return r.saveErr }
func (r *stubSessionRepo) ByTokenHash(_ context.Context, _ sessionvo.TokenHash) (session.Session, error) {
	return session.Session{}, nil
}
func (r *stubSessionRepo) DeleteAllForUser(_ context.Context, _ uservo.UserID) error { return nil }
func (r *stubSessionRepo) DeleteExpired(_ context.Context, _ time.Time) (int64, error) {
	return 0, nil
}

type stubHasher struct {
	verifyOK  bool
	verifyErr error
}

func (h *stubHasher) Hash(_ password.Password) (password.PasswordHash, error) {
	return password.PasswordHash{}, nil
}
func (h *stubHasher) Verify(_ string, _ password.PasswordHash) (bool, error) {
	return h.verifyOK, h.verifyErr
}

type stubSecrets struct {
	token    sessionvo.Token
	tokenErr error
}

func (s *stubSecrets) NewSessionToken() (sessionvo.Token, error) { return s.token, s.tokenErr }
func (s *stubSecrets) NewAPITokenSecret() (apitoken.Secret, error) {
	return apitoken.Secret{}, nil
}
