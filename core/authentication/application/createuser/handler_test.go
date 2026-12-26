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
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	"github.com/usegavel/gavel/core/authentication/infrastructure/organizationmembers"
	"github.com/usegavel/gavel/core/organization/application/adduser"
	"github.com/usegavel/gavel/core/organization/application/memberbyemail"
	"github.com/usegavel/gavel/core/organization/application/memberbyslug"
	"github.com/usegavel/gavel/core/organization/application/tenant/provision"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/organizationtest"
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

func (h *countingHasher) Hash(plain password.Password) (password.PasswordHash, error) {
	h.hashes++
	return h.FakeHasher.Hash(plain)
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

	organization := organizationmembers.New(
		adduser.NewHandler(tenants, users), memberbyemail.NewHandler(users), memberbyslug.NewHandler(tenants, users),
		provision.NewHandler(memorg.NewProvisioner(tenants, users)))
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
	ok, err := s.hasher.Verify("hunter22", credential.Hash())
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
	organization := organizationmembers.New(
		adduser.NewHandler(s.tenants, s.users), memberbyemail.NewHandler(s.users), memberbyslug.NewHandler(s.tenants, s.users),
		provision.NewHandler(memorg.NewProvisioner(s.tenants, s.users)))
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
	organization := organizationmembers.New(
		adduser.NewHandler(s.tenants, s.users), memberbyemail.NewHandler(s.users), memberbyslug.NewHandler(s.tenants, s.users),
		provision.NewHandler(memorg.NewProvisioner(s.tenants, s.users)))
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
