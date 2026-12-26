package login_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/login"
	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/session"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	sessionvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/organizationtest"
)

var (
	testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)
)

type setup struct {
	tenants     *memorg.TenantRepository
	users       *memorg.UserRepository
	credentials *memauth.PasswordCredentialRepository
	sessions    *memauth.SessionRepository
	hasher      *memauth.FakeHasher
	secrets     *memauth.FakeSecretGenerator
	tenant      tenant.Tenant
	user        user.User
	handler     *login.Handler
}

func newSetup(t *testing.T) *setup {
	t.Helper()
	tenants := memorg.NewTenantRepository()
	users := memorg.NewUserRepository()
	credentials := memauth.NewPasswordCredentialRepository()
	sessions := memauth.NewSessionRepository()
	hasher := memauth.NewFakeHasher()
	secrets := memauth.NewFakeSecretGenerator()

	slug, _ := tenantvo.NewSlug("acme")
	foundTenant, _ := tenant.NewTenant(slug, organizationtest.TenantDisplayName(t, "Acme"), testTime)
	foundTenant.ClearEvents()
	require.NoError(t, tenants.Save(context.Background(), foundTenant))

	email, _ := uservo.NewEmail("alice@example.com")
	foundUser, err := user.NewUser(foundTenant.ID(), email, organizationtest.UserDisplayName(t, "Alice"), uservo.RoleAdmin, testTime)
	require.NoError(t, err)
	foundUser.ClearEvents()
	require.NoError(t, users.Save(context.Background(), foundUser))
	foundUser, err = users.ByID(context.Background(), foundUser.ID())
	require.NoError(t, err)
	initial, err := password.NewPassword("hunter22")
	require.NoError(t, err)
	hash, err := hasher.Hash(context.Background(), initial)
	require.NoError(t, err)
	credential, err := passwordcredential.NewPasswordCredential(foundUser.ID(), hash, false, testTime)
	require.NoError(t, err)
	require.NoError(t, credentials.Save(context.Background(), credential))

	return &setup{
		tenants:     tenants,
		users:       users,
		credentials: credentials,
		sessions:    sessions,
		hasher:      hasher,
		secrets:     secrets,
		tenant:      foundTenant,
		user:        foundUser,
		handler:     login.NewHandler(authenticationtest.Members(tenants, users), credentials, sessions, hasher, secrets),
	}
}

func TestExecuteLoginSuccess(t *testing.T) {
	setup := newSetup(t)
	cmd, err := login.NewCommand("acme", "alice@example.com", "hunter22", testTime, 24*time.Hour)
	require.NoError(t, err)

	result, err := setup.handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.Equal(t, setup.user.ID().String(), result.UserID)
	assert.Equal(t, setup.tenant.ID().String(), result.TenantID)
	assert.NotEmpty(t, result.SessionToken)
	assert.Equal(t, testTime.Add(24*time.Hour), result.SessionExpiresAt)
	require.Len(t, result.Events, 1)
	assert.Equal(t, session.EventNameCreated, result.Events[0].Name)

	tok, _ := sessionvo.NewToken(result.SessionToken)
	hash := sessionvo.HashToken(tok)
	session, err := setup.sessions.ByTokenHash(context.Background(), hash)
	require.NoError(t, err)
	assert.True(t, setup.user.ID().Equal(session.UserID()))

	got, err := setup.users.ByID(context.Background(), setup.user.ID())
	require.NoError(t, err)
	assert.Equal(t, setup.user.Version(), got.Version(), "logging in must not write the user")
	assert.False(t, result.MustChangePassword)
}

func TestExecuteReportsThatThePasswordMustBeChanged(t *testing.T) {
	setup := newSetup(t)
	credential, err := setup.credentials.ByUserID(context.Background(), setup.user.ID())
	require.NoError(t, err)
	hash, err := setup.hasher.Hash(context.Background(), mustPassword(t, "temporary-pass"))
	require.NoError(t, err)
	require.NoError(t, credential.ReplaceWithTemporary(hash, testTime.Add(time.Minute)))
	credential.ClearEvents()
	require.NoError(t, setup.credentials.Save(context.Background(), credential))
	cmd, _ := login.NewCommand("acme", "alice@example.com", "temporary-pass", testTime.Add(time.Hour), time.Hour)

	result, err := setup.handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.True(t, result.MustChangePassword)
}

func mustPassword(t *testing.T, raw string) password.Password {
	t.Helper()
	p, err := password.NewPassword(raw)
	require.NoError(t, err)
	return p
}

func TestExecuteRejectsWrongPassword(t *testing.T) {
	setup := newSetup(t)
	cmd, _ := login.NewCommand("acme", "alice@example.com", "wrong", testTime, time.Hour)
	_, err := setup.handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.ErrorIs(t, err, login.ErrInvalidCredentials)
}

func TestExecuteRejectsUnknownTenant(t *testing.T) {
	setup := newSetup(t)
	cmd, _ := login.NewCommand("nope", "alice@example.com", "hunter22", testTime, time.Hour)
	_, err := setup.handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.ErrorIs(t, err, login.ErrInvalidCredentials)
}

func TestExecuteRejectsSuspendedTenant(t *testing.T) {
	setup := newSetup(t)
	require.NoError(t, setup.tenant.Suspend(testTime.Add(time.Minute)))
	setup.tenant.ClearEvents()
	require.NoError(t, setup.tenants.Save(context.Background(), setup.tenant))

	cmd, _ := login.NewCommand("acme", "alice@example.com", "hunter22", testTime, time.Hour)
	_, err := setup.handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.ErrorIs(t, err, login.ErrInvalidCredentials)
}

func TestExecuteRejectsInactiveUser(t *testing.T) {
	setup := newSetup(t)
	require.NoError(t, setup.user.Deactivate(testTime.Add(time.Minute)))
	setup.user.ClearEvents()
	require.NoError(t, setup.users.Save(context.Background(), setup.user))

	cmd, _ := login.NewCommand("acme", "alice@example.com", "hunter22", testTime, time.Hour)
	_, err := setup.handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.ErrorIs(t, err, login.ErrInvalidCredentials)
}

func TestExecuteRejectsUnknownEmail(t *testing.T) {
	setup := newSetup(t)
	cmd, _ := login.NewCommand("acme", "missing@example.com", "hunter22", testTime, time.Hour)
	_, err := setup.handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.ErrorIs(t, err, login.ErrInvalidCredentials)
}

func TestNewCommandRejectsInvalidInputs(t *testing.T) {
	cases := []struct {
		name string
		fn   func() (login.Command, error)
	}{
		{name: "empty tenant slug", fn: func() (login.Command, error) {
			return login.NewCommand("", "a@b.com", "pass", testTime, time.Hour)
		}},
		{name: "empty email", fn: func() (login.Command, error) {
			return login.NewCommand("acme", "", "pass", testTime, time.Hour)
		}},
		{name: "empty password", fn: func() (login.Command, error) {
			return login.NewCommand("acme", "a@b.com", "", testTime, time.Hour)
		}},
		{name: "zero time", fn: func() (login.Command, error) {
			return login.NewCommand("acme", "a@b.com", "pass", time.Time{}, time.Hour)
		}},
		{name: "non-positive ttl", fn: func() (login.Command, error) {
			return login.NewCommand("acme", "a@b.com", "pass", testTime, 0)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.fn()
			require.Error(t, err)
			assert.ErrorIs(t, err, login.ErrInvalidCommand)
		})
	}
}

type countingHasher struct {
	*memauth.FakeHasher
	verifications  int
	whileVerifying func()
	verifyErr      error
}

func (h *countingHasher) Verify(ctx context.Context, attempt string, hash password.PasswordHash) (bool, error) {
	h.verifications++
	ok, err := h.FakeHasher.Verify(ctx, attempt, hash)
	if h.whileVerifying != nil {
		h.whileVerifying()
	}
	if h.verifyErr != nil {
		return false, h.verifyErr
	}
	return ok, err
}

func (s *setup) handlerWith(hasher *countingHasher) *login.Handler {
	return login.NewHandler(authenticationtest.Members(s.tenants, s.users), s.credentials, s.sessions, hasher, s.secrets)
}

func attemptAt(t *testing.T, handler *login.Handler, plain string, at time.Time) (login.Result, error) {
	t.Helper()
	cmd, err := login.NewCommand("acme", "alice@example.com", plain, at, time.Hour)
	require.NoError(t, err)
	return handler.Execute(context.Background(), cmd)
}

func failedAttemptsOf(t *testing.T, s *setup) int {
	t.Helper()
	credential := storedCredential(t, s)
	return credential.FailedAttempts()
}

func storedCredential(t *testing.T, s *setup) passwordcredential.PasswordCredential {
	t.Helper()
	credential, err := s.credentials.ByUserID(context.Background(), s.user.ID())
	require.NoError(t, err)
	return credential
}

func TestTheAnswerNamesBothReasonsBecauseItIsTheSameForBoth(t *testing.T) {
	assert.EqualError(t, login.ErrInvalidCredentials, "invalid credentials, or too many attempts: try again in 15 minutes")
}

func TestEveryRefusalDoesTheSameHashingWorkAsAWrongPassword(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(t *testing.T, s *setup)
		tenant  string
		email   string
		plain   string
	}{
		{name: "right password", tenant: "acme", email: "alice@example.com", plain: "hunter22"},
		{name: "wrong password", tenant: "acme", email: "alice@example.com", plain: "wrong-pass"},
		{name: "unknown tenant", tenant: "nowhere", email: "alice@example.com", plain: "hunter22"},
		{name: "unknown member", tenant: "acme", email: "nobody@example.com", plain: "hunter22"},
		{name: "member without a credential", tenant: "acme", email: "alice@example.com", plain: "hunter22",
			prepare: func(t *testing.T, s *setup) { s.credentials = memauth.NewPasswordCredentialRepository() }},
		{name: "member deactivated", tenant: "acme", email: "alice@example.com", plain: "hunter22",
			prepare: func(t *testing.T, s *setup) {
				u, err := s.users.ByID(context.Background(), s.user.ID())
				require.NoError(t, err)
				require.NoError(t, u.Deactivate(testTime))
				u.ClearEvents()
				require.NoError(t, s.users.Save(context.Background(), u))
			}},
		{name: "credential refusing attempts", tenant: "acme", email: "alice@example.com", plain: "hunter22",
			prepare: func(t *testing.T, s *setup) {
				c := storedCredential(t, s)
				for i := 0; i < passwordcredential.MaxFailedAttempts; i++ {
					require.NoError(t, c.RecordAttempt(testTime))
				}
				require.NoError(t, s.credentials.Save(context.Background(), c))
			}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := newSetup(t)
			if tc.prepare != nil {
				tc.prepare(t, s)
			}
			hasher := &countingHasher{FakeHasher: s.hasher}
			handler := s.handlerWith(hasher)
			hasher.verifications = 0
			cmd, err := login.NewCommand(tc.tenant, tc.email, tc.plain, testTime.Add(time.Minute), time.Hour)
			require.NoError(t, err)

			_, _ = handler.Execute(context.Background(), cmd)

			assert.Equal(t, 1, hasher.verifications)
		})
	}
}

func TestTheAttemptIsRecordedBeforeThePasswordIsChecked(t *testing.T) {
	s := newSetup(t)
	hasher := &countingHasher{FakeHasher: s.hasher, verifyErr: assert.AnError}

	_, err := attemptAt(t, s.handlerWith(hasher), "hunter22", testTime.Add(time.Minute))

	require.ErrorIs(t, err, assert.AnError)
	assert.Equal(t, 1, failedAttemptsOf(t, s), "an attempt that never ended still counts")
}

func TestAttemptsStartOverWhenThePasswordIsRight(t *testing.T) {
	s := newSetup(t)
	handler := s.handlerWith(&countingHasher{FakeHasher: s.hasher})
	for i := 0; i < 3; i++ {
		_, err := attemptAt(t, handler, "wrong-pass", testTime.Add(time.Duration(i)*time.Second))
		require.ErrorIs(t, err, login.ErrInvalidCredentials)
	}
	require.Equal(t, 3, failedAttemptsOf(t, s))

	_, err := attemptAt(t, handler, "hunter22", testTime.Add(time.Minute))

	require.NoError(t, err)
	assert.Zero(t, failedAttemptsOf(t, s))
}

func TestTenFailuresRefuseEvenTheRightPasswordForFifteenMinutesFromTheLastOne(t *testing.T) {
	s := newSetup(t)
	handler := s.handlerWith(&countingHasher{FakeHasher: s.hasher})
	last := testTime
	for i := 0; i < passwordcredential.MaxFailedAttempts; i++ {
		last = testTime.Add(time.Duration(i) * time.Second)
		_, err := attemptAt(t, handler, "wrong-pass", last)
		require.ErrorIs(t, err, login.ErrInvalidCredentials)
	}

	_, err := attemptAt(t, handler, "hunter22", last.Add(time.Minute))
	require.ErrorIs(t, err, login.ErrInvalidCredentials, "the right password is refused while the credential refuses attempts")
	_, err = attemptAt(t, handler, "hunter22", last.Add(passwordcredential.LockDuration-time.Second))
	require.ErrorIs(t, err, login.ErrInvalidCredentials, "a refused attempt does not push the end of the refusal")

	_, err = attemptAt(t, handler, "hunter22", last.Add(passwordcredential.LockDuration))
	require.NoError(t, err)
}

func TestAPasswordThatChangesWhileItIsBeingCheckedNeverOpensASession(t *testing.T) {
	s := newSetup(t)
	hasher := &countingHasher{FakeHasher: s.hasher}
	hasher.whileVerifying = func() {
		hasher.whileVerifying = nil
		credential := storedCredential(t, s)
		newHash, err := s.hasher.Hash(context.Background(), mustPassword(t, "brand-new-pass"))
		require.NoError(t, err)
		require.NoError(t, credential.Change(newHash, testTime.Add(2*time.Minute)))
		credential.ClearEvents()
		require.NoError(t, s.credentials.Save(context.Background(), credential))
	}

	_, err := attemptAt(t, s.handlerWith(hasher), "hunter22", testTime.Add(time.Minute))

	require.ErrorIs(t, err, login.ErrInvalidCredentials)
	_, err = attemptAt(t, s.handlerWith(&countingHasher{FakeHasher: s.hasher}), "hunter22", testTime.Add(3*time.Minute))
	require.ErrorIs(t, err, login.ErrInvalidCredentials, "the old password never comes back")
}
