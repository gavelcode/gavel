package memberbyid_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/application/memberbyid"
	"github.com/usegavel/gavel/core/organization/application/tenant/provision"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/organizationtest"
)

var testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

type world struct {
	tenants *memorg.TenantRepository
	users   *memorg.UserRepository
	result  provision.Result
	handler *memberbyid.Handler
}

func newWorld(t *testing.T) world {
	t.Helper()
	tenants := memorg.NewTenantRepository()
	users := memorg.NewUserRepository()
	cmd, err := provision.NewCommand("acme", "Acme", "admin@acme.com", "Administrator", testTime)
	require.NoError(t, err)
	result, err := provision.NewHandler(memorg.NewProvisioner(tenants, users)).Execute(context.Background(), cmd)
	require.NoError(t, err)
	return world{tenants: tenants, users: users, result: result, handler: memberbyid.NewHandler(tenants, users)}
}

func newAdmittedWorld(t *testing.T) world {
	t.Helper()
	scene := newWorld(t)
	organizationtest.Admit(t, scene.users, scene.result.AdminUserID, testTime)
	return scene
}

func (w world) ask(t *testing.T) (memberbyid.Result, error) {
	t.Helper()
	query, err := memberbyid.NewQuery(w.result.AdminUserID)
	require.NoError(t, err)
	found, err := w.handler.Execute(context.Background(), query)
	if err != nil {
		return memberbyid.Result{}, fmt.Errorf("ask for the member: %w", err)
	}
	return found, nil
}

func TestExecuteAdmitsAnActiveMemberOfAnActiveTenant(t *testing.T) {
	scene := newAdmittedWorld(t)

	found, err := scene.ask(t)

	require.NoError(t, err)
	assert.Equal(t, scene.result.TenantID, found.TenantID)
	assert.Equal(t, "admin", found.Role)
	assert.True(t, found.Admitted)
	assert.True(t, found.PersonActive)
	assert.True(t, found.OrganizationActive)
	assert.Equal(t, testTime, found.ActiveSince)
}

func TestExecuteDoesNotAdmitAMemberOfASuspendedTenant(t *testing.T) {
	scene := newAdmittedWorld(t)
	id, err := tenantvo.ParseTenantID(scene.result.TenantID)
	require.NoError(t, err)
	home, err := scene.tenants.ByID(context.Background(), id)
	require.NoError(t, err)
	require.NoError(t, home.Suspend(testTime.Add(time.Hour)))
	home.ClearEvents()
	require.NoError(t, scene.tenants.Save(context.Background(), home))

	found, err := scene.ask(t)

	require.NoError(t, err)
	assert.False(t, found.Admitted)
	assert.True(t, found.PersonActive)
	assert.False(t, found.OrganizationActive)
}

func TestExecuteDoesNotAdmitADeactivatedMember(t *testing.T) {
	scene := newAdmittedWorld(t)
	id, err := uservo.ParseUserID(scene.result.AdminUserID)
	require.NoError(t, err)
	member, err := scene.users.ByID(context.Background(), id)
	require.NoError(t, err)
	require.NoError(t, member.Deactivate(organizationtest.OtherAdministrators(t, 1), testTime.Add(time.Hour)))
	member.ClearEvents()
	require.NoError(t, scene.users.Save(context.Background(), member))

	found, err := scene.ask(t)

	require.NoError(t, err)
	assert.False(t, found.Admitted)
	assert.False(t, found.PersonActive)
	assert.True(t, found.OrganizationActive)
}

func TestExecuteSaysWhenThereIsNoSuchMember(t *testing.T) {
	scene := newAdmittedWorld(t)
	query, err := memberbyid.NewQuery(uuid.NewString())
	require.NoError(t, err)

	_, err = scene.handler.Execute(context.Background(), query)

	assert.ErrorIs(t, err, user.ErrUserNotFound)
}

func TestNewQueryRefusesWhatIsNotAnID(t *testing.T) {
	_, err := memberbyid.NewQuery("nope")
	assert.ErrorIs(t, err, memberbyid.ErrInvalidQuery)
}

func TestNewHandlerPanicsOnNilRepositories(t *testing.T) {
	assert.Panics(t, func() { memberbyid.NewHandler(nil, memorg.NewUserRepository()) })
	assert.Panics(t, func() { memberbyid.NewHandler(memorg.NewTenantRepository(), nil) })
}

func TestExecuteGivesTheMomentTheTenantCameBackWhenItIsLaterThanTheOneOfTheMember(t *testing.T) {
	scene := newAdmittedWorld(t)
	id, err := tenantvo.ParseTenantID(scene.result.TenantID)
	require.NoError(t, err)
	home, err := scene.tenants.ByID(context.Background(), id)
	require.NoError(t, err)
	require.NoError(t, home.Suspend(testTime.Add(time.Hour)))
	reactivatedAt := testTime.Add(2 * time.Hour)
	require.NoError(t, home.Activate(reactivatedAt))
	home.ClearEvents()
	require.NoError(t, scene.tenants.Save(context.Background(), home))

	found, err := scene.ask(t)

	require.NoError(t, err)
	assert.True(t, found.Admitted)
	assert.Equal(t, reactivatedAt, found.ActiveSince)
}

func TestExecuteDoesNotAdmitAMemberWhoHasNoPasswordYetAndSaysSo(t *testing.T) {
	scene := newWorld(t)

	found, err := scene.ask(t)

	require.NoError(t, err)
	assert.False(t, found.Admitted)
	assert.True(t, found.Pending)
}
