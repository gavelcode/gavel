package admituser_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/application/admituser"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/organizationtest"
)

var testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

type office struct {
	users    *memorg.UserRepository
	tenantID tenant.TenantID
	handler  *admituser.Handler
}

func newOffice(t *testing.T) office {
	t.Helper()
	users := memorg.NewUserRepository()
	return office{users: users, tenantID: tenant.NewTenantID(uuid.New()), handler: admituser.NewHandler(users)}
}

func (o office) pending(t *testing.T, email string) user.User {
	t.Helper()
	created, err := user.NewPendingUser(o.tenantID, organizationtest.UserEmail(t, email), organizationtest.UserDisplayName(t, "Person"), uservo.RoleAdmin, testTime)
	require.NoError(t, err)
	created.ClearEvents()
	require.NoError(t, o.users.Save(context.Background(), created))
	return created
}

func (o office) admit(t *testing.T, member user.User, at time.Time) (admituser.Result, error) {
	t.Helper()
	cmd, err := admituser.NewCommand(o.tenantID.String(), member.ID().String(), at)
	require.NoError(t, err)
	result, err := o.handler.Execute(context.Background(), cmd)
	if err != nil {
		return admituser.Result{}, fmt.Errorf("admit the person: %w", err)
	}
	return result, nil
}

func TestExecuteMakesAPendingPersonActiveFromThatMomentAndSaysSo(t *testing.T) {
	office := newOffice(t)
	member := office.pending(t, "a@example.com")
	admittedAt := testTime.Add(time.Hour)

	result, err := office.admit(t, member, admittedAt)

	require.NoError(t, err)
	require.Len(t, result.Events, 1)
	assert.Equal(t, user.EventNameUserActivated, result.Events[0].Name)
	stored, err := office.users.ByID(context.Background(), member.ID())
	require.NoError(t, err)
	assert.True(t, stored.IsActive())
	assert.False(t, stored.IsPending())
	assert.Equal(t, admittedAt, stored.ActiveSince())
}

func TestExecuteLeavesAnActivePersonAsTheyWereWhenItIsRepeated(t *testing.T) {
	office := newOffice(t)
	member := office.pending(t, "a@example.com")
	_, err := office.admit(t, member, testTime.Add(time.Hour))
	require.NoError(t, err)
	before, err := office.users.ByID(context.Background(), member.ID())
	require.NoError(t, err)

	again, err := office.admit(t, member, testTime.Add(2*time.Hour))

	require.NoError(t, err)
	assert.Empty(t, again.Events)
	after, err := office.users.ByID(context.Background(), member.ID())
	require.NoError(t, err)
	assert.Equal(t, before.ActiveSince(), after.ActiveSince())
	assert.Equal(t, before.Version(), after.Version())
}

func TestExecuteDoesNotFindWhoBelongsToAnotherOrganization(t *testing.T) {
	office := newOffice(t)
	stranger := newOffice(t).pending(t, "z@example.com")

	_, err := office.admit(t, stranger, testTime)

	require.ErrorIs(t, err, user.ErrUserNotFound)
}

func TestNewCommandRefusesWhatCannotBeDone(t *testing.T) {
	_, err := admituser.NewCommand("not-a-uuid", uuid.NewString(), testTime)
	require.ErrorIs(t, err, admituser.ErrInvalidCommand)
	_, err = admituser.NewCommand(uuid.NewString(), "not-a-uuid", testTime)
	require.ErrorIs(t, err, admituser.ErrInvalidCommand)
	_, err = admituser.NewCommand(uuid.NewString(), uuid.NewString(), time.Time{})
	require.ErrorIs(t, err, admituser.ErrInvalidCommand)
}

func TestNewHandlerPanicsOnNilUsers(t *testing.T) {
	assert.Panics(t, func() { admituser.NewHandler(nil) })
}
