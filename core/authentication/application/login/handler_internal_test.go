package login

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/session"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	sessionvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/organization/organizationtest"
)

var internalTestTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

func aliceCommand() Command {
	return Command{tenantSlug: "acme", email: "alice@example.com", plainPassword: "hunter22", occurredAt: internalTestTime, sessionTTL: time.Hour}
}

func newHandlerWith(t *testing.T, organization members.Members, sessions *stubSessionRepo, hasher *stubHasher, secrets *stubSecrets) *Handler {
	t.Helper()
	return NewHandler(context.Background(), organization, &stubCredentials{credential: seedInternalCredential(t)}, sessions, hasher, secrets, time.Now)
}

func TestNewHandlerPanicsOnNilCollaborators(t *testing.T) {
	assert.Panics(t, func() {
		NewHandler(context.Background(), nil, &stubCredentials{}, &stubSessionRepo{}, &stubHasher{}, &stubSecrets{}, time.Now)
	})
	assert.Panics(t, func() {
		NewHandler(context.Background(), &stubMembers{}, nil, &stubSessionRepo{}, &stubHasher{}, &stubSecrets{}, time.Now)
	})
	assert.Panics(t, func() {
		NewHandler(context.Background(), &stubMembers{}, &stubCredentials{}, nil, &stubHasher{}, &stubSecrets{}, time.Now)
	})
	assert.Panics(t, func() {
		NewHandler(context.Background(), &stubMembers{}, &stubCredentials{}, &stubSessionRepo{}, nil, &stubSecrets{}, time.Now)
	})
	assert.Panics(t, func() {
		NewHandler(context.Background(), &stubMembers{}, &stubCredentials{}, &stubSessionRepo{}, &stubHasher{}, nil, time.Now)
	})
}

func TestExecuteReturnsErrInvalidCredentialsOnBadSlug(t *testing.T) {
	handler := newHandlerWith(t, &stubMembers{member: admittedMember(t)}, &stubSessionRepo{}, &stubHasher{verifyOK: true}, &stubSecrets{})
	cmd := aliceCommand()
	cmd.tenantSlug = "INVALID SLUG!"

	_, err := handler.Execute(context.Background(), cmd)

	require.ErrorIs(t, err, ErrInvalidCredentials)
}

func TestExecuteReturnsErrInvalidCredentialsOnBadEmail(t *testing.T) {
	handler := newHandlerWith(t, &stubMembers{member: admittedMember(t)}, &stubSessionRepo{}, &stubHasher{verifyOK: true}, &stubSecrets{})
	cmd := aliceCommand()
	cmd.email = "not-an-email"

	_, err := handler.Execute(context.Background(), cmd)

	assert.ErrorIs(t, err, ErrInvalidCredentials)
}

func TestExecuteReturnsErrorOnMembersInfraFailure(t *testing.T) {
	handler := newHandlerWith(t, &stubMembers{err: errors.New("db broken")}, &stubSessionRepo{}, &stubHasher{}, &stubSecrets{})

	_, err := handler.Execute(context.Background(), aliceCommand())

	require.Error(t, err)
	require.NotErrorIs(t, err, ErrInvalidCredentials)
	assert.Contains(t, err.Error(), "find member")
}

func TestExecuteReturnsErrorOnCredentialInfraFailure(t *testing.T) {
	handler := NewHandler(context.Background(), &stubMembers{member: admittedMember(t)}, &stubCredentials{err: errors.New("db broken")},
		&stubSessionRepo{}, &stubHasher{}, &stubSecrets{}, time.Now)

	_, err := handler.Execute(context.Background(), aliceCommand())

	require.Error(t, err)
	require.NotErrorIs(t, err, ErrInvalidCredentials)
	assert.Contains(t, err.Error(), "find password credential")
}

func TestExecuteReturnsErrorOnHasherVerifyFailure(t *testing.T) {
	handler := newHandlerWith(t, &stubMembers{member: admittedMember(t)}, &stubSessionRepo{}, &stubHasher{verifyErr: errors.New("hasher broken")}, &stubSecrets{})

	_, err := handler.Execute(context.Background(), aliceCommand())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "verify password")
}

func TestExecuteReturnsErrorOnSecretGeneratorFailure(t *testing.T) {
	handler := newHandlerWith(t, &stubMembers{member: admittedMember(t)}, &stubSessionRepo{}, &stubHasher{verifyOK: true}, &stubSecrets{tokenErr: errors.New("entropy depleted")})

	_, err := handler.Execute(context.Background(), aliceCommand())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "generate session token")
}

func TestExecuteReturnsErrorOnSessionSaveFailure(t *testing.T) {
	tok := authenticationtest.SessionToken(t, "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")
	handler := newHandlerWith(t, &stubMembers{member: admittedMember(t)}, &stubSessionRepo{saveErr: errors.New("save broken")}, &stubHasher{verifyOK: true}, &stubSecrets{token: tok})

	_, err := handler.Execute(context.Background(), aliceCommand())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "save session")
}

func TestExecuteReturnsErrorOnNewSessionFailure(t *testing.T) {
	tok := authenticationtest.SessionToken(t, "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")
	handler := newHandlerWith(t, &stubMembers{member: admittedMember(t)}, &stubSessionRepo{}, &stubHasher{verifyOK: true}, &stubSecrets{token: tok})
	cmd := aliceCommand()
	cmd.sessionTTL = -time.Hour

	_, err := handler.Execute(context.Background(), cmd)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "new session")
}

func admittedMember(t *testing.T) members.Member {
	t.Helper()
	email := organizationtest.UserEmail(t, "alice@example.com")
	return members.Member{
		UserID: uservo.NewUserID(uuid.New()), TenantID: tenantvo.NewTenantID(uuid.New()),
		Email: email, DisplayName: "Alice", Role: uservo.RoleAdmin, Admitted: true,
	}
}

func seedInternalCredential(t *testing.T) passwordcredential.PasswordCredential {
	t.Helper()
	hash, err := password.NewPasswordHash("$argon2id$v=19$m=65536,t=3,p=4$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g")
	require.NoError(t, err)
	credential, err := passwordcredential.NewPasswordCredential(uservo.NewUserID(uuid.New()), hash, false, internalTestTime)
	require.NoError(t, err)
	return credential
}

type stubMembers struct {
	members.Members
	member members.Member
	err    error
}

func (s *stubMembers) BySlugAndEmail(_ context.Context, _ tenantvo.Slug, _ uservo.Email) (members.Member, error) {
	return s.member, s.err
}

type stubCredentials struct {
	credential passwordcredential.PasswordCredential
	err        error
}

func (r *stubCredentials) Save(_ context.Context, _ passwordcredential.PasswordCredential) error {
	return nil
}
func (r *stubCredentials) ByUserID(_ context.Context, _ uservo.UserID) (passwordcredential.PasswordCredential, error) {
	if r.err != nil {
		return passwordcredential.PasswordCredential{}, r.err
	}
	return r.credential, nil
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

func (h *stubHasher) Hash(_ context.Context, _ password.Password) (password.PasswordHash, error) {
	return password.PasswordHash{}, nil
}
func (h *stubHasher) Verify(_ context.Context, _ string, _ password.PasswordHash) (bool, error) {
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
