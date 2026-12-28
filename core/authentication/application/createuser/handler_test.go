package createuser_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/createuser"
	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/application/temporarypassword"
	"github.com/usegavel/gavel/core/authentication/application/unfinishedmember"
	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/repositories"
	"github.com/usegavel/gavel/core/authentication/domain/services"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/organizationtest"
	"github.com/usegavel/gavel/core/platform/application/event"
	"github.com/usegavel/gavel/core/platform/domain/failure"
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
	hash, err := h.FakeHasher.Hash(ctx, plain)
	if err != nil {
		return password.PasswordHash{}, fmt.Errorf("hash with the fake hasher: %w", err)
	}
	return hash, nil
}

func handlerOver(organization members.Members, credentials repositories.PasswordCredentialRepository, hasher services.PasswordHasher) *createuser.Handler {
	giver := temporarypassword.NewGiver(organization, credentials, memauth.NewSessionRepository(), hasher)
	return createuser.NewHandler(organization, unfinishedmember.NewFinder(organization), giver)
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
		handler: handlerOver(organization, credentials, hasher),
	}
}

func (s *setup) command(t *testing.T, email, plain string, mustChange bool) createuser.Command {
	t.Helper()
	cmd, err := createuser.NewCommand(s.tenant.ID().String(), email, "Alice", "admin", plain, mustChange, testTime)
	require.NoError(t, err)
	return cmd
}

func TestExecuteCreatesTheMemberAndItsCredential(t *testing.T) {
	world := newSetup(t)

	result, err := world.handler.Execute(context.Background(), world.command(t, "alice@example.com", "hunter22", true))

	require.NoError(t, err)
	assert.Equal(t, "alice@example.com", result.Email)
	assert.Equal(t, "admin", result.Role)
	uid, err := uservo.ParseUserID(result.UserID)
	require.NoError(t, err)
	saved, err := world.users.ByID(context.Background(), uid)
	require.NoError(t, err)
	assert.True(t, saved.IsActive())
	credential, err := world.credentials.ByUserID(context.Background(), uid)
	require.NoError(t, err)
	assert.True(t, credential.MustChange())
	assert.Equal(t, testTime, credential.ChangedAt())
	ok, err := world.hasher.Verify(context.Background(), "hunter22", credential.Hash())
	require.NoError(t, err)
	assert.True(t, ok)
}

func TestExecuteSaysThatThePersonWasCreatedAndGotAPassword(t *testing.T) {
	world := newSetup(t)

	result, err := world.handler.Execute(context.Background(), world.command(t, "alice@example.com", "hunter22", true))

	require.NoError(t, err)
	assert.Equal(t, []string{user.EventNameUserCreated, passwordcredential.EventNamePasswordSet, user.EventNameUserActivated}, eventNames(result.Events))
}

func eventNames(events []event.Event) []string {
	names := make([]string, 0, len(events))
	for _, each := range events {
		names = append(names, each.Name)
	}
	return names
}

func TestExecuteRefusesAPasswordThatBreaksTheRuleBeforeWritingAnything(t *testing.T) {
	world := newSetup(t)

	_, err := createuser.NewCommand(world.tenant.ID().String(), "alice@example.com", "Alice", "admin", "short", false, testTime)

	require.ErrorIs(t, err, createuser.ErrInvalidCommand)
	require.ErrorIs(t, err, password.ErrInvalid)
	count, err := world.users.CountByTenant(context.Background(), world.tenant.ID())
	require.NoError(t, err)
	assert.Equal(t, 0, count)
	assert.Equal(t, 0, world.hasher.hashes)
}

func TestExecuteRejectsMissingTenant(t *testing.T) {
	world := newSetup(t)
	cmd, err := createuser.NewCommand(uuid.NewString(), "alice@example.com", "Alice", "admin", "hunter22", false, testTime)
	require.NoError(t, err)

	_, err = world.handler.Execute(context.Background(), cmd)

	require.ErrorIs(t, err, members.ErrTenantNotFound)
}

func TestExecuteRejectsSuspendedTenant(t *testing.T) {
	world := newSetup(t)
	require.NoError(t, world.tenant.Suspend(testTime.Add(time.Hour)))
	world.tenant.ClearEvents()
	require.NoError(t, world.tenants.Save(context.Background(), world.tenant))

	_, err := world.handler.Execute(context.Background(), world.command(t, "alice@example.com", "hunter22", false))

	require.ErrorIs(t, err, uservo.ErrInvalidUser)
}

func TestExecuteRefusesAnEmailThatAlreadyHasACredential(t *testing.T) {
	world := newSetup(t)
	_, err := world.handler.Execute(context.Background(), world.command(t, "alice@example.com", "hunter22", false))
	require.NoError(t, err)

	_, err = world.handler.Execute(context.Background(), world.command(t, "alice@example.com", "another-pass", false))

	require.ErrorIs(t, err, members.ErrEmailTaken)
	require.ErrorIs(t, err, user.ErrEmailAlreadyInUse)
}

func TestExecuteGivesACredentialToAMemberThatWasLeftWithoutOne(t *testing.T) {
	world := newSetup(t)
	failing := &failingCredentials{PasswordCredentialRepository: world.credentials, failures: 1}
	organization := authenticationtest.Members(world.tenants, world.users)
	handler := handlerOver(organization, failing, world.hasher)
	cmd := world.command(t, "alice@example.com", "hunter22", true)

	_, err := handler.Execute(context.Background(), cmd)
	require.Error(t, err, "the credential could not be stored")
	count, err := world.users.CountByTenant(context.Background(), world.tenant.ID())
	require.NoError(t, err)
	require.Equal(t, 1, count, "the member was added before the failure")

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err, "repeating the request completes it instead of answering a conflict")
	uid, err := uservo.ParseUserID(result.UserID)
	require.NoError(t, err)
	credential, err := world.credentials.ByUserID(context.Background(), uid)
	require.NoError(t, err)
	assert.True(t, credential.MustChange())
	count, err = world.users.CountByTenant(context.Background(), world.tenant.ID())
	require.NoError(t, err)
	assert.Equal(t, 1, count, "no second member")
}

func (s *setup) handlerLosingTheCredential(failures int) *createuser.Handler {
	failing := &failingCredentials{PasswordCredentialRepository: s.credentials, failures: failures}
	organization := authenticationtest.Members(s.tenants, s.users)
	return handlerOver(organization, failing, s.hasher)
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
		repeat func(t *testing.T, world *setup) createuser.Command
	}{
		{name: "other role", repeat: func(t *testing.T, world *setup) createuser.Command {
			t.Helper()
			return world.commandAs(t, "alice@example.com", "Alice", "admin")
		}},
		{name: "other name", repeat: func(t *testing.T, world *setup) createuser.Command {
			t.Helper()
			return world.commandAs(t, "alice@example.com", "Alicia", "viewer")
		}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			world := newSetup(t)
			handler := world.handlerLosingTheCredential(1)
			_, err := handler.Execute(context.Background(), world.commandAs(t, "alice@example.com", "Alice", "viewer"))
			require.Error(t, err)

			_, err = handler.Execute(context.Background(), testCase.repeat(t, world))

			require.ErrorIs(t, err, createuser.ErrMemberWithoutPassword)
			assert.Equal(t, failure.Conflict, failure.Of(err))
			var classified failure.Failure
			require.ErrorAs(t, err, &classified)
			assert.Equal(t, "a member with this email exists without a password, as viewer named Alice: repeat the request with that role and name to complete it", classified.Error())
			uid, lookupErr := world.users.ByEmail(context.Background(), world.tenant.ID(), mustEmail(t, "alice@example.com"))
			require.NoError(t, lookupErr)
			_, credErr := world.credentials.ByUserID(context.Background(), uid.ID())
			assert.ErrorIs(t, credErr, passwordcredential.ErrNotFound, "nothing was given to the member")
		})
	}
}

func TestExecuteCompletesAMemberWhenTheRepeatedRequestIsTheSame(t *testing.T) {
	world := newSetup(t)
	handler := world.handlerLosingTheCredential(1)
	same := world.commandAs(t, "alice@example.com", "Alice", "viewer")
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
	world := newSetup(t)
	organization := authenticationtest.Members(world.tenants, world.users)
	finder := unfinishedmember.NewFinder(organization)
	giver := temporarypassword.NewGiver(organization, world.credentials, memauth.NewSessionRepository(), world.hasher)
	assert.Panics(t, func() { createuser.NewHandler(nil, finder, giver) })
	assert.Panics(t, func() { createuser.NewHandler(organization, nil, giver) })
	assert.Panics(t, func() { createuser.NewHandler(organization, finder, nil) })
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
	if err := f.PasswordCredentialRepository.Save(ctx, credential); err != nil {
		return fmt.Errorf("save the credential: %w", err)
	}
	return nil
}

func (s *setup) pendingWithCredential(t *testing.T) user.User {
	t.Helper()
	email := organizationtest.UserEmail(t, "alice@example.com")
	pending, err := user.NewPendingUser(s.tenant.ID(), email, organizationtest.UserDisplayName(t, "Alice"), uservo.RoleAdmin, testTime)
	require.NoError(t, err)
	pending.ClearEvents()
	require.NoError(t, s.users.Save(context.Background(), pending))
	authenticationtest.Credential(t, s.credentials, s.hasher, pending.ID(), "stored-before-the-crash", true, testTime)
	return pending
}

func TestExecuteTellsThePersonExistsAndFinishesAdmittingWhoAlreadyHasTheCredentialOfAnotherRequest(t *testing.T) {
	world := newSetup(t)
	pending := world.pendingWithCredential(t)

	_, err := world.handler.Execute(context.Background(), world.command(t, "alice@example.com", "hunter22", true))

	require.ErrorIs(t, err, members.ErrEmailTaken, "the credential is another request's: only one password is the good one")
	admitted, err := world.users.ByID(context.Background(), pending.ID())
	require.NoError(t, err)
	assert.True(t, admitted.IsActive(), "the half done work is finished, so the person can enter")
	stored, err := world.credentials.ByUserID(context.Background(), pending.ID())
	require.NoError(t, err)
	matches, verifyErr := world.hasher.Verify(context.Background(), "stored-before-the-crash", stored.Hash())
	require.NoError(t, verifyErr)
	assert.True(t, matches)
}

func TestExecuteToCompleteReplacesTheCredentialThatWasLeftBehind(t *testing.T) {
	world := newSetup(t)
	pending := world.pendingWithCredential(t)

	_, err := world.handler.Execute(context.Background(), world.command(t, "alice@example.com", "hunter22", true).ToComplete())

	require.NoError(t, err, "who completes an administrator at start chooses the password")
	admitted, err := world.users.ByID(context.Background(), pending.ID())
	require.NoError(t, err)
	assert.True(t, admitted.IsActive())
	stored, err := world.credentials.ByUserID(context.Background(), pending.ID())
	require.NoError(t, err)
	matches, verifyErr := world.hasher.Verify(context.Background(), "hunter22", stored.Hash())
	require.NoError(t, verifyErr)
	assert.True(t, matches)
}
