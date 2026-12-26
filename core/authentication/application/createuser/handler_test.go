package createuser_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/createuser"
	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/organizationtest"
	"github.com/usegavel/gavel/core/shared/domain/failure"
)

var testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

type setup struct {
	tenants     *memorg.TenantRepository
	users       *memorg.UserRepository
	credentials *memauth.PasswordCredentialRepository
	hasher      *countingHasher
	tenant      tenant.Tenant
	handler     *createuser.Handler
}

type countingHasher struct {
	*memauth.FakeHasher
	hashes int
}

func (h *countingHasher) Hash(ctx context.Context, plain password.Password) (password.PasswordHash, error) {
	h.hashes++
	return h.FakeHasher.Hash(ctx, plain)
}

func newSetup(t *testing.T) *setup {
	t.Helper()
	tenants := memorg.NewTenantRepository()
	users := memorg.NewUserRepository()
	credentials := memauth.NewPasswordCredentialRepository()
	hasher := &countingHasher{FakeHasher: memauth.NewFakeHasher()}

	slug, err := tenantvo.NewSlug("acme")
	require.NoError(t, err)
	foundTenant, err := tenant.NewTenant(slug, organizationtest.TenantDisplayName(t, "Acme"), testTime)
	require.NoError(t, err)
	foundTenant.ClearEvents()
	require.NoError(t, tenants.Save(context.Background(), foundTenant))

	organization := authenticationtest.Members(tenants, users)
	return &setup{
		tenants: tenants, users: users, credentials: credentials, hasher: hasher, tenant: foundTenant,
		handler: createuser.NewHandler(organization, credentials, hasher),
	}
}

func (s *setup) command(t *testing.T, email, plain string, mustChange bool) createuser.Command {
	t.Helper()
	cmd, err := createuser.NewCommand(s.tenant.ID().String(), email, "Alice", "admin", plain, mustChange, testTime)
	require.NoError(t, err)
	return cmd
}

func TestExecuteCreatesTheMemberAndItsCredential(t *testing.T) {
	s := newSetup(t)

	result, err := s.handler.Execute(context.Background(), s.command(t, "alice@example.com", "hunter22", true))

	require.NoError(t, err)
	assert.Equal(t, "alice@example.com", result.Email)
	assert.Equal(t, "admin", result.Role)
	uid, err := uservo.ParseUserID(result.UserID)
	require.NoError(t, err)
	saved, err := s.users.ByID(context.Background(), uid)
	require.NoError(t, err)
	assert.True(t, saved.IsActive())
	credential, err := s.credentials.ByUserID(context.Background(), uid)
	require.NoError(t, err)
	assert.True(t, credential.MustChange())
	assert.Equal(t, testTime, credential.ChangedAt())
	ok, err := s.hasher.Verify(context.Background(), "hunter22", credential.Hash())
	require.NoError(t, err)
	assert.True(t, ok)
}

func TestExecuteRefusesAPasswordThatBreaksTheRuleBeforeWritingAnything(t *testing.T) {
	s := newSetup(t)

	_, err := createuser.NewCommand(s.tenant.ID().String(), "alice@example.com", "Alice", "admin", "short", false, testTime)

	require.ErrorIs(t, err, createuser.ErrInvalidCommand)
	require.ErrorIs(t, err, password.ErrInvalid)
	count, err := s.users.CountByTenant(context.Background(), s.tenant.ID())
	require.NoError(t, err)
	assert.Equal(t, 0, count)
	assert.Equal(t, 0, s.hasher.hashes)
}

func TestExecuteRejectsMissingTenant(t *testing.T) {
	s := newSetup(t)
	cmd, err := createuser.NewCommand(uuid.NewString(), "alice@example.com", "Alice", "admin", "hunter22", false, testTime)
	require.NoError(t, err)

	_, err = s.handler.Execute(context.Background(), cmd)

	require.ErrorIs(t, err, members.ErrTenantNotFound)
}

func TestExecuteRejectsSuspendedTenant(t *testing.T) {
	s := newSetup(t)
	require.NoError(t, s.tenant.Suspend(testTime.Add(time.Hour)))
	s.tenant.ClearEvents()
	require.NoError(t, s.tenants.Save(context.Background(), s.tenant))

	_, err := s.handler.Execute(context.Background(), s.command(t, "alice@example.com", "hunter22", false))

	require.ErrorIs(t, err, uservo.ErrInvalidUser)
}

func TestExecuteRefusesAnEmailThatAlreadyHasACredential(t *testing.T) {
	s := newSetup(t)
	_, err := s.handler.Execute(context.Background(), s.command(t, "alice@example.com", "hunter22", false))
	require.NoError(t, err)

	_, err = s.handler.Execute(context.Background(), s.command(t, "alice@example.com", "another-pass", false))

	require.ErrorIs(t, err, members.ErrEmailTaken)
	require.ErrorIs(t, err, user.ErrEmailAlreadyInUse)
}

func TestExecuteGivesACredentialToAMemberThatWasLeftWithoutOne(t *testing.T) {
	s := newSetup(t)
	failing := &failingCredentials{PasswordCredentialRepository: s.credentials, failures: 1}
	organization := authenticationtest.Members(s.tenants, s.users)
	handler := createuser.NewHandler(organization, failing, s.hasher)
	cmd := s.command(t, "alice@example.com", "hunter22", true)

	_, err := handler.Execute(context.Background(), cmd)
	require.Error(t, err, "the credential could not be stored")
	count, err := s.users.CountByTenant(context.Background(), s.tenant.ID())
	require.NoError(t, err)
	require.Equal(t, 1, count, "the member was added before the failure")

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err, "repeating the request completes it instead of answering a conflict")
	uid, err := uservo.ParseUserID(result.UserID)
	require.NoError(t, err)
	credential, err := s.credentials.ByUserID(context.Background(), uid)
	require.NoError(t, err)
	assert.True(t, credential.MustChange())
	count, err = s.users.CountByTenant(context.Background(), s.tenant.ID())
	require.NoError(t, err)
	assert.Equal(t, 1, count, "no second member")
}

func (s *setup) handlerLosingTheCredential(failures int) *createuser.Handler {
	failing := &failingCredentials{PasswordCredentialRepository: s.credentials, failures: failures}
	organization := authenticationtest.Members(s.tenants, s.users)
	return createuser.NewHandler(organization, failing, s.hasher)
}

func (s *setup) commandAs(t *testing.T, email, name, role string) createuser.Command {
	t.Helper()
	cmd, err := createuser.NewCommand(s.tenant.ID().String(), email, name, role, "hunter22", false, testTime)
	require.NoError(t, err)
	return cmd
}

func TestExecuteDoesNotCompleteAMemberWithTheRoleOrNameOfAnotherRequest(t *testing.T) {
	tests := []struct {
		name   string
		repeat func(s *setup, t *testing.T) createuser.Command
	}{
		{name: "other role", repeat: func(s *setup, t *testing.T) createuser.Command {
			return s.commandAs(t, "alice@example.com", "Alice", "admin")
		}},
		{name: "other name", repeat: func(s *setup, t *testing.T) createuser.Command {
			return s.commandAs(t, "alice@example.com", "Alicia", "viewer")
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := newSetup(t)
			handler := s.handlerLosingTheCredential(1)
			_, err := handler.Execute(context.Background(), s.commandAs(t, "alice@example.com", "Alice", "viewer"))
			require.Error(t, err)

			_, err = handler.Execute(context.Background(), tc.repeat(s, t))

			require.ErrorIs(t, err, createuser.ErrMemberWithoutPassword)
			assert.Equal(t, failure.Conflict, failure.Of(err))
			var classified failure.Failure
			require.ErrorAs(t, err, &classified)
			assert.Equal(t, "a member with this email exists without a password, as viewer named Alice: repeat the request with that role and name to complete it", classified.Error())
			uid, lookupErr := s.users.ByEmail(context.Background(), s.tenant.ID(), mustEmail(t, "alice@example.com"))
			require.NoError(t, lookupErr)
			_, credErr := s.credentials.ByUserID(context.Background(), uid.ID())
			assert.ErrorIs(t, credErr, passwordcredential.ErrNotFound, "nothing was given to the member")
		})
	}
}

func TestExecuteCompletesAMemberWhenTheRepeatedRequestIsTheSame(t *testing.T) {
	s := newSetup(t)
	handler := s.handlerLosingTheCredential(1)
	same := s.commandAs(t, "alice@example.com", "Alice", "viewer")
	_, err := handler.Execute(context.Background(), same)
	require.Error(t, err)

	result, err := handler.Execute(context.Background(), same)

	require.NoError(t, err)
	assert.Equal(t, "viewer", result.Role)
}

func mustEmail(t *testing.T, raw string) uservo.Email {
	t.Helper()
	email, err := uservo.NewEmail(raw)
	require.NoError(t, err)
	return email
}

func TestNewCommandRejectsInvalidInputs(t *testing.T) {
	tests := []struct {
		name string
		fn   func() (createuser.Command, error)
	}{
		{name: "empty tenant", fn: func() (createuser.Command, error) {
			return createuser.NewCommand("", "a@b.com", "A", "admin", "hunter22", false, testTime)
		}},
		{name: "empty email", fn: func() (createuser.Command, error) {
			return createuser.NewCommand(uuid.NewString(), "", "A", "admin", "hunter22", false, testTime)
		}},
		{name: "empty name", fn: func() (createuser.Command, error) {
			return createuser.NewCommand(uuid.NewString(), "a@b.com", "", "admin", "hunter22", false, testTime)
		}},
		{name: "empty role", fn: func() (createuser.Command, error) {
			return createuser.NewCommand(uuid.NewString(), "a@b.com", "A", "", "hunter22", false, testTime)
		}},
		{name: "short password", fn: func() (createuser.Command, error) {
			return createuser.NewCommand(uuid.NewString(), "a@b.com", "A", "admin", "short", false, testTime)
		}},
		{name: "zero time", fn: func() (createuser.Command, error) {
			return createuser.NewCommand(uuid.NewString(), "a@b.com", "A", "admin", "hunter22", false, time.Time{})
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.fn()
			require.Error(t, err)
			assert.ErrorIs(t, err, createuser.ErrInvalidCommand)
		})
	}
}

func TestNewHandlerPanicsOnNilCollaborators(t *testing.T) {
	s := newSetup(t)
	organization := authenticationtest.Members(s.tenants, s.users)
	assert.Panics(t, func() { createuser.NewHandler(nil, s.credentials, s.hasher) })
	assert.Panics(t, func() { createuser.NewHandler(organization, nil, s.hasher) })
	assert.Panics(t, func() { createuser.NewHandler(organization, s.credentials, nil) })
}

type failingCredentials struct {
	*memauth.PasswordCredentialRepository
	failures int
}

func (f *failingCredentials) Save(ctx context.Context, credential passwordcredential.PasswordCredential) error {
	if f.failures > 0 {
		f.failures--
		return errors.New("database went away")
	}
	return f.PasswordCredentialRepository.Save(ctx, credential)
}
