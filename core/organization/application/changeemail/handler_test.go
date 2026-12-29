package changeemail_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/application/changeemail"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/organizationtest"
)

var testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

type office struct {
	tenants *memorg.TenantRepository
	users   *memorg.UserRepository
	home    tenant.Tenant
	handler *changeemail.Handler
}

func newOffice(t *testing.T) office {
	t.Helper()
	tenants := memorg.NewTenantRepository()
	users := memorg.NewUserRepository()
	home, err := tenant.NewTenant(organizationtest.TenantSlug(t, "acme"), organizationtest.TenantDisplayName(t, "Acme"), testTime)
	require.NoError(t, err)
	home.ClearEvents()
	require.NoError(t, tenants.Save(context.Background(), home))
	return office{tenants: tenants, users: users, home: home, handler: changeemail.NewHandler(tenants, users)}
}

func (o office) member(t *testing.T, email uservo.Email) user.User {
	t.Helper()
	created, err := user.NewUser(o.home.ID(), email, organizationtest.UserDisplayName(t, "Person"), uservo.RoleViewer, testTime)
	require.NoError(t, err)
	created.ClearEvents()
	require.NoError(t, o.users.Save(context.Background(), created))
	return created
}

func (o office) change(t *testing.T, current, next string) (changeemail.Result, error) {
	t.Helper()
	cmd, err := changeemail.NewCommand("acme", current, next, testTime.Add(time.Hour))
	require.NoError(t, err)
	result, err := o.handler.Execute(context.Background(), cmd)
	if err != nil {
		return changeemail.Result{}, fmt.Errorf("change the email: %w", err)
	}
	return result, nil
}

func TestExecuteGivesThePersonTheirNewEmailAndSaysSo(t *testing.T) {
	office := newOffice(t)
	member := office.member(t, organizationtest.UserEmail(t, "ops@corp.com"))

	result, err := office.change(t, "ops@corp.com", "Ops@Corp.org")

	require.NoError(t, err)
	assert.Equal(t, member.ID().String(), result.UserID)
	assert.Equal(t, "ops@corp.org", result.Email)
	assert.True(t, result.Changed)
	require.Len(t, result.Events, 1)
	assert.Equal(t, user.EventNameUserEmailChanged, result.Events[0].Name)
	stored, err := office.users.ByID(context.Background(), member.ID())
	require.NoError(t, err)
	assert.Equal(t, "ops@corp.org", stored.Email().String())
	_, err = office.users.ByEmail(context.Background(), office.home.ID(), organizationtest.UserEmail(t, "ops@corp.com"))
	require.ErrorIs(t, err, user.ErrUserNotFound, "the old address no longer belongs to anyone")
}

type countingUsers struct {
	*memorg.UserRepository
	saves int
}

func (c *countingUsers) Save(ctx context.Context, member user.User) error {
	c.saves++
	if err := c.UserRepository.Save(ctx, member); err != nil {
		return fmt.Errorf("save the person: %w", err)
	}
	return nil
}

func TestExecuteSaysWhenTheEmailWasAlreadyTheOneTheyHaveAndWritesNothing(t *testing.T) {
	office := newOffice(t)
	office.member(t, organizationtest.UserEmail(t, "ops@corp.com"))
	users := &countingUsers{UserRepository: office.users}
	handler := changeemail.NewHandler(office.tenants, users)
	cmd, err := changeemail.NewCommand("acme", "ops@corp.com", "Ops@Corp.com", testTime.Add(time.Hour))
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.False(t, result.Changed)
	assert.Empty(t, result.Events)
	assert.Zero(t, users.saves)
}

func TestExecuteFindsAPersonWhoseStoredEmailWasAcceptedBeforeTheRuleOfTheContract(t *testing.T) {
	office := newOffice(t)
	stored, err := uservo.ReconstituteEmail("ops@corp.com,")
	require.NoError(t, err)
	member := office.member(t, stored)

	result, err := office.change(t, "ops@corp.com,", "ops@corp.com")

	require.NoError(t, err)
	assert.Equal(t, member.ID().String(), result.UserID)
	assert.Equal(t, "ops@corp.com", result.Email)
}

func TestExecuteRefusesAnAddressThatIsTakenInTheOrganization(t *testing.T) {
	office := newOffice(t)
	office.member(t, organizationtest.UserEmail(t, "ops@corp.com"))
	other := office.member(t, organizationtest.UserEmail(t, "dev@corp.com"))

	_, err := office.change(t, "ops@corp.com", "dev@corp.com")

	require.ErrorIs(t, err, user.ErrEmailAlreadyInUse)
	stored, findErr := office.users.ByID(context.Background(), other.ID())
	require.NoError(t, findErr)
	assert.Equal(t, "dev@corp.com", stored.Email().String())
}

func TestExecuteSaysWhenNobodyHasThatEmailOrTheOrganizationDoesNotExist(t *testing.T) {
	office := newOffice(t)

	_, err := office.change(t, "nobody@corp.com", "ops@corp.com")
	require.ErrorIs(t, err, user.ErrUserNotFound)

	cmd, err := changeemail.NewCommand("elsewhere", "ops@corp.com", "dev@corp.com", testTime)
	require.NoError(t, err)
	_, err = office.handler.Execute(context.Background(), cmd)
	require.ErrorIs(t, err, tenant.ErrTenantNotFound)
}

func TestNewCommandRefusesANewAddressTheServerWouldRefuse(t *testing.T) {
	for _, next := range []string{"", "ops@corp.com,", "ops@corp..com", "no-at-sign"} {
		_, err := changeemail.NewCommand("acme", "ops@corp.com", next, testTime)

		require.ErrorIs(t, err, changeemail.ErrInvalidCommand, next)
	}
	_, err := changeemail.NewCommand("", "ops@corp.com", "dev@corp.com", testTime)
	require.ErrorIs(t, err, changeemail.ErrInvalidCommand)
	_, err = changeemail.NewCommand("acme", " ", "dev@corp.com", testTime)
	require.ErrorIs(t, err, changeemail.ErrInvalidCommand)
	_, err = changeemail.NewCommand("acme", "ops@corp.com", "dev@corp.com", time.Time{})
	require.ErrorIs(t, err, changeemail.ErrInvalidCommand)
}

var errStoreDown = errors.New("the store is down")

type downUsers struct {
	*memorg.UserRepository
}

func (downUsers) Save(context.Context, user.User) error { return errStoreDown }

func TestExecuteSaysWhatItWasDoingWhenTheStoreIsDown(t *testing.T) {
	office := newOffice(t)
	office.member(t, organizationtest.UserEmail(t, "ops@corp.com"))
	handler := changeemail.NewHandler(office.tenants, downUsers{UserRepository: office.users})
	cmd, err := changeemail.NewCommand("acme", "ops@corp.com", "dev@corp.com", testTime)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)

	require.ErrorIs(t, err, errStoreDown)
	assert.Contains(t, err.Error(), "save the person with their new email")
}

func TestNewHandlerPanicsOnNilCollaborators(t *testing.T) {
	office := newOffice(t)

	assert.Panics(t, func() { changeemail.NewHandler(nil, office.users) })
	assert.Panics(t, func() { changeemail.NewHandler(office.tenants, nil) })
}
