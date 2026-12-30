package changemember_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/application/changemember"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/organizationtest"
	"github.com/usegavel/gavel/core/platform/application/apperr"
)

var testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

type office struct {
	users    *memorg.UserRepository
	tenantID tenant.TenantID
	handler  *changemember.Handler
}

func newOffice(t *testing.T) office {
	t.Helper()
	users := memorg.NewUserRepository()
	return office{users: users, tenantID: tenant.NewTenantID(uuid.New()), handler: changemember.NewHandler(users)}
}

func (o office) member(t *testing.T, email string, role uservo.Role) user.User {
	t.Helper()
	created, err := user.NewUser(o.tenantID, organizationtest.UserEmail(t, email), organizationtest.UserDisplayName(t, "Person"), role, testTime)
	require.NoError(t, err)
	created.ClearEvents()
	require.NoError(t, o.users.Save(context.Background(), created))
	return created
}

func (o office) stored(t *testing.T, member user.User) *user.User {
	t.Helper()
	found, err := o.users.ByID(context.Background(), member.ID())
	require.NoError(t, err)
	return &found
}

func (o office) change(t *testing.T, member user.User, role *string, active *bool, at time.Time) (changemember.Result, error) {
	t.Helper()
	cmd, err := changemember.NewCommand(o.tenantID.String(), member.ID().String(), role, active, uservo.RoleAdmin.Permissions().Strings(), at)
	require.NoError(t, err)
	result, err := o.handler.Execute(context.Background(), cmd)
	if err != nil {
		return changemember.Result{}, fmt.Errorf("change the member: %w", err)
	}
	return result, nil
}

func text(value string) *string { return &value }

func flag(value bool) *bool { return &value }

func TestExecuteChangesOnlyTheRole(t *testing.T) {
	office := newOffice(t)
	member := office.member(t, "a@example.com", uservo.RoleViewer)

	result, err := office.change(t, member, text("maintainer"), nil, testTime.Add(time.Hour))

	require.NoError(t, err)
	assert.Equal(t, "maintainer", result.Role)
	assert.True(t, result.IsActive)
	require.Len(t, result.Events, 1)
	assert.Equal(t, user.EventNameUserRoleChanged, result.Events[0].Name)
}

func TestExecuteDeactivatesAndActivatesAgain(t *testing.T) {
	office := newOffice(t)
	office.member(t, "keeps@example.com", uservo.RoleAdmin)
	member := office.member(t, "a@example.com", uservo.RoleViewer)

	off, err := office.change(t, member, nil, flag(false), testTime.Add(time.Hour))
	require.NoError(t, err)
	on, err := office.change(t, member, nil, flag(true), testTime.Add(2*time.Hour))

	require.NoError(t, err)
	assert.False(t, off.IsActive)
	assert.True(t, on.IsActive)
	assert.Equal(t, testTime.Add(2*time.Hour), office.stored(t, member).ActiveSince())
}

func TestExecuteChangesTheRoleAndDeactivatesAtOnceWhenAnotherAdministratorRemains(t *testing.T) {
	office := newOffice(t)
	office.member(t, "keeps@example.com", uservo.RoleAdmin)
	member := office.member(t, "a@example.com", uservo.RoleAdmin)

	result, err := office.change(t, member, text("viewer"), flag(false), testTime.Add(time.Hour))

	require.NoError(t, err)
	assert.Equal(t, "viewer", result.Role)
	assert.False(t, result.IsActive)
	assert.Len(t, result.Events, 2)
	stored := office.stored(t, member)
	assert.Equal(t, uservo.RoleViewer, stored.Role())
	assert.False(t, stored.IsActive())
	assert.Equal(t, 2, stored.Version())
}

func TestExecuteLeavesTheLastAdministratorAsTheyWereWhenAskedToDemoteAndDeactivateThem(t *testing.T) {
	office := newOffice(t)
	last := office.member(t, "a@example.com", uservo.RoleAdmin)

	_, err := office.change(t, last, text("viewer"), flag(false), testTime.Add(time.Hour))

	require.ErrorIs(t, err, user.ErrLastAdministrator)
	assert.Equal(t, apperr.Conflict, apperr.Of(err))
	stored := office.stored(t, last)
	assert.Equal(t, uservo.RoleAdmin, stored.Role())
	assert.True(t, stored.IsActive())
	assert.Equal(t, 1, stored.Version())
}

func TestExecuteLeavesWhoWasActivatedAsTheyWereWhenTheRoleIsRefused(t *testing.T) {
	office := newOffice(t)
	last := office.member(t, "a@example.com", uservo.RoleAdmin)

	_, err := office.change(t, last, nil, flag(false), testTime.Add(time.Hour))

	require.ErrorIs(t, err, user.ErrLastAdministrator)
	assert.True(t, office.stored(t, last).IsActive())
}

func TestExecuteChangesNothingWhenAskedForWhatIsAlreadySo(t *testing.T) {
	office := newOffice(t)
	office.member(t, "keeps@example.com", uservo.RoleAdmin)
	member := office.member(t, "a@example.com", uservo.RoleMaintainer)
	before := office.stored(t, member)

	result, err := office.change(t, member, text("maintainer"), flag(true), testTime.Add(time.Hour))

	require.NoError(t, err)
	assert.Empty(t, result.Events)
	assert.Equal(t, "maintainer", result.Role)
	assert.True(t, result.IsActive)
	after := office.stored(t, member)
	assert.Equal(t, before.Version(), after.Version())
	assert.Equal(t, before.ActiveSince(), after.ActiveSince())
}

func TestExecuteRepeatedRequestChangesOnceAndTheSecondIsTheSame(t *testing.T) {
	office := newOffice(t)
	office.member(t, "keeps@example.com", uservo.RoleAdmin)
	member := office.member(t, "a@example.com", uservo.RoleViewer)

	first, err := office.change(t, member, text("maintainer"), flag(false), testTime.Add(time.Hour))
	require.NoError(t, err)
	version := office.stored(t, member).Version()
	second, err := office.change(t, member, text("maintainer"), flag(false), testTime.Add(2*time.Hour))

	require.NoError(t, err)
	assert.Len(t, first.Events, 2)
	assert.Empty(t, second.Events)
	assert.Equal(t, first.Role, second.Role)
	assert.Equal(t, first.IsActive, second.IsActive)
	assert.Equal(t, version, office.stored(t, member).Version())
}

func TestExecuteActivatesFirstSoTheRoleRuleSeesTheResult(t *testing.T) {
	office := newOffice(t)
	office.member(t, "keeps@example.com", uservo.RoleAdmin)
	away := office.member(t, "a@example.com", uservo.RoleViewer)
	_, err := office.change(t, away, nil, flag(false), testTime.Add(time.Hour))
	require.NoError(t, err)

	result, err := office.change(t, away, text("admin"), flag(true), testTime.Add(2*time.Hour))

	require.NoError(t, err)
	assert.Equal(t, "admin", result.Role)
	assert.True(t, result.IsActive)
}

func TestExecuteDoesNotFindWhoBelongsToAnotherOrganization(t *testing.T) {
	office := newOffice(t)
	stranger := newOffice(t).member(t, "z@example.com", uservo.RoleViewer)

	_, err := office.change(t, stranger, text("admin"), nil, testTime)

	assert.ErrorIs(t, err, user.ErrUserNotFound)
}

func TestNewCommandTellsTheCallerToSendARoleAStateOrBoth(t *testing.T) {
	_, err := changemember.NewCommand(uuid.NewString(), uuid.NewString(), nil, nil, uservo.RoleAdmin.Permissions().Strings(), testTime)

	require.ErrorIs(t, err, changemember.ErrInvalidCommand)
	assert.Contains(t, err.Error(), "send a role, is_active or both")
}

func TestNewCommandRefusesWhatCannotBeDone(t *testing.T) {
	tenantID, userID := uuid.NewString(), uuid.NewString()
	for name, build := range map[string]func() error{
		"nothing asked": func() error {
			_, err := changemember.NewCommand(tenantID, userID, nil, nil, uservo.RoleAdmin.Permissions().Strings(), testTime)
			if err != nil {
				return fmt.Errorf("build the command: %w", err)
			}
			return nil
		},
		"a role that does not exist": func() error {
			_, err := changemember.NewCommand(tenantID, userID, text("owner"), nil, uservo.RoleAdmin.Permissions().Strings(), testTime)
			if err != nil {
				return fmt.Errorf("build the command: %w", err)
			}
			return nil
		},
		"an empty role": func() error {
			_, err := changemember.NewCommand(tenantID, userID, text(" "), nil, uservo.RoleAdmin.Permissions().Strings(), testTime)
			if err != nil {
				return fmt.Errorf("build the command: %w", err)
			}
			return nil
		},
		"not a tenant": func() error {
			_, err := changemember.NewCommand("nope", userID, text("viewer"), nil, uservo.RoleAdmin.Permissions().Strings(), testTime)
			if err != nil {
				return fmt.Errorf("build the command: %w", err)
			}
			return nil
		},
		"not a person": func() error {
			_, err := changemember.NewCommand(tenantID, "nope", text("viewer"), nil, uservo.RoleAdmin.Permissions().Strings(), testTime)
			if err != nil {
				return fmt.Errorf("build the command: %w", err)
			}
			return nil
		},
		"no time": func() error {
			_, err := changemember.NewCommand(tenantID, userID, text("viewer"), nil, uservo.RoleAdmin.Permissions().Strings(), time.Time{})
			if err != nil {
				return fmt.Errorf("build the command: %w", err)
			}
			return nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			assert.ErrorIs(t, build(), changemember.ErrInvalidCommand)
		})
	}
}

func TestNewHandlerPanicsOnNilUsers(t *testing.T) {
	assert.Panics(t, func() { changemember.NewHandler(nil) })
}

func (o office) pendingAdministrator(t *testing.T, email string) user.User {
	t.Helper()
	created, err := user.NewPendingUser(o.tenantID, organizationtest.UserEmail(t, email), organizationtest.UserDisplayName(t, "Person"), uservo.RoleAdmin, testTime)
	require.NoError(t, err)
	created.ClearEvents()
	require.NoError(t, o.users.Save(context.Background(), created))
	return created
}

func TestExecuteDoesNotCountAnAdministratorWhoCannotEnterYetAsAnotherOne(t *testing.T) {
	office := newOffice(t)
	last := office.member(t, "a@example.com", uservo.RoleAdmin)
	office.pendingAdministrator(t, "half@example.com")

	_, err := office.change(t, last, text("viewer"), nil, testTime.Add(time.Hour))

	require.ErrorIs(t, err, user.ErrLastAdministrator)
	assert.Equal(t, uservo.RoleAdmin, office.stored(t, last).Role())
}

func TestExecuteDoesNotActivateWhoHasNoPasswordYet(t *testing.T) {
	office := newOffice(t)
	office.member(t, "keeps@example.com", uservo.RoleAdmin)
	pending := office.pendingAdministrator(t, "half@example.com")

	_, err := office.change(t, pending, nil, flag(true), testTime.Add(time.Hour))

	require.ErrorIs(t, err, user.ErrNoPasswordYet)
	assert.False(t, office.stored(t, pending).IsActive())
}

func (o office) changeBy(t *testing.T, asker uservo.Permissions, member user.User, role *string, active *bool) error {
	t.Helper()
	cmd, err := changemember.NewCommand(o.tenantID.String(), member.ID().String(), role, active, asker.Strings(), testTime.Add(time.Hour))
	require.NoError(t, err)
	_, err = o.handler.Execute(context.Background(), cmd)
	if err != nil {
		return fmt.Errorf("change the member: %w", err)
	}
	return nil
}

var whoManagesPeople = uservo.NewPermissions(uservo.PermissionManagePeople)

func TestExecuteDoesNotRaiseToAdministratorWhoMayNotMakeOne(t *testing.T) {
	for _, asked := range []string{"admin", "Admin", " admin "} {
		t.Run(asked, func(t *testing.T) {
			office := newOffice(t)
			viewer := office.member(t, "viewer@example.com", uservo.RoleViewer)
			maintainer := office.member(t, "maintainer@example.com", uservo.RoleMaintainer)

			viewerErr := office.changeBy(t, whoManagesPeople, viewer, text(asked), nil)
			maintainerErr := office.changeBy(t, whoManagesPeople, maintainer, text(asked), nil)

			require.ErrorIs(t, viewerErr, uservo.ErrNotAllowedToMakeAdministrators)
			require.ErrorIs(t, maintainerErr, uservo.ErrNotAllowedToMakeAdministrators)
			assert.Equal(t, apperr.Forbidden, apperr.Of(viewerErr))
			assert.Equal(t, uservo.RoleViewer, office.stored(t, viewer).Role())
			assert.Equal(t, uservo.RoleMaintainer, office.stored(t, maintainer).Role())
		})
	}
}

func TestExecuteDoesNotRaiseAndActivateInOneRequestWhoMayNotMakeAdministrators(t *testing.T) {
	office := newOffice(t)
	office.member(t, "keeps@example.com", uservo.RoleAdmin)
	asleep := office.member(t, "asleep@example.com", uservo.RoleViewer)
	require.NoError(t, office.changeBy(t, uservo.RoleAdmin.Permissions(), asleep, nil, flag(false)))

	err := office.changeBy(t, whoManagesPeople, asleep, text("admin"), flag(true))

	require.ErrorIs(t, err, uservo.ErrNotAllowedToMakeAdministrators)
	stored := office.stored(t, asleep)
	assert.Equal(t, uservo.RoleViewer, stored.Role())
	assert.False(t, stored.IsActive())
}

func TestExecuteChangesToTheOtherRolesForWhoManagesPeopleAndToAdministratorForWhoMakesThem(t *testing.T) {
	office := newOffice(t)
	office.member(t, "keeps@example.com", uservo.RoleAdmin)
	viewer := office.member(t, "viewer@example.com", uservo.RoleViewer)
	maintainer := office.member(t, "maintainer@example.com", uservo.RoleMaintainer)

	require.NoError(t, office.changeBy(t, whoManagesPeople, viewer, text("maintainer"), nil))
	require.NoError(t, office.changeBy(t, whoManagesPeople, maintainer, text("viewer"), nil))
	require.NoError(t, office.changeBy(t, uservo.RoleAdmin.Permissions(), viewer, text("admin"), nil))

	assert.Equal(t, uservo.RoleAdmin, office.stored(t, viewer).Role())
	assert.Equal(t, uservo.RoleViewer, office.stored(t, maintainer).Role())
}

func TestExecuteSaysTheMemberIsNotFoundBeforeSayingItMayNotMakeAdministrators(t *testing.T) {
	office := newOffice(t)
	stranger, err := user.NewUser(tenant.NewTenantID(uuid.New()), organizationtest.UserEmail(t, "stranger@example.com"), organizationtest.UserDisplayName(t, "Stranger"), uservo.RoleViewer, testTime)
	require.NoError(t, err)

	err = office.changeBy(t, whoManagesPeople, stranger, text("admin"), nil)

	require.Error(t, err)
	assert.Equal(t, apperr.NotFound, apperr.Of(err))
}

func (o office) pendingMember(t *testing.T, email string, role uservo.Role) user.User {
	t.Helper()
	created, err := user.NewPendingUser(o.tenantID, organizationtest.UserEmail(t, email), organizationtest.UserDisplayName(t, "Person"), role, testTime)
	require.NoError(t, err)
	created.ClearEvents()
	require.NoError(t, o.users.Save(context.Background(), created))
	return created
}

func (o office) deactivated(t *testing.T, email string, role uservo.Role) user.User {
	t.Helper()
	member := o.member(t, email, role)
	require.NoError(t, o.changeBy(t, uservo.RoleAdmin.Permissions(), member, nil, flag(false)))
	return member
}

func TestExecuteRefusesWhatLeavesAnAdministratorThatTheAskerMayNotMake(t *testing.T) {
	tests := []struct {
		name   string
		member func(o office) user.User
		role   *string
		active *bool
	}{
		{name: "raise a viewer", member: func(o office) user.User { return o.member(t, "v@example.com", uservo.RoleViewer) }, role: text("admin")},
		{name: "raise a maintainer", member: func(o office) user.User { return o.member(t, "m@example.com", uservo.RoleMaintainer) }, role: text("admin")},
		{name: "raise and deactivate", member: func(o office) user.User { return o.member(t, "v@example.com", uservo.RoleViewer) }, role: text("admin"), active: flag(false)},
		{name: "raise a deactivated one and activate", member: func(o office) user.User { return o.deactivated(t, "v@example.com", uservo.RoleViewer) }, role: text("admin"), active: flag(true)},
		{name: "activate a deactivated administrator", member: func(o office) user.User { return o.deactivated(t, "a@example.com", uservo.RoleAdmin) }, active: flag(true)},
		{name: "activate a deactivated administrator naming the role", member: func(o office) user.User { return o.deactivated(t, "a@example.com", uservo.RoleAdmin) }, role: text("admin"), active: flag(true)},
		{name: "activate an unfinished administrator", member: func(o office) user.User { return o.pendingMember(t, "p@example.com", uservo.RoleAdmin) }, active: flag(true)},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			office := newOffice(t)
			office.member(t, "keeps@example.com", uservo.RoleAdmin)
			member := tcase.member(office)
			before := *office.stored(t, member)

			err := office.changeBy(t, whoManagesPeople, member, tcase.role, tcase.active)

			require.ErrorIs(t, err, uservo.ErrNotAllowedToMakeAdministrators)
			after := office.stored(t, member)
			assert.Equal(t, before.Role(), after.Role())
			assert.Equal(t, before.IsActive(), after.IsActive())
			assert.Equal(t, before.Version(), after.Version())
		})
	}
}

func TestExecuteAllowsWhatLeavesNoNewAdministrator(t *testing.T) {
	tests := []struct {
		name   string
		member func(o office) user.User
		role   *string
		active *bool
	}{
		{name: "the same role of an active administrator", member: func(o office) user.User { return o.member(t, "a@example.com", uservo.RoleAdmin) }, role: text("admin")},
		{name: "the same role and active", member: func(o office) user.User { return o.member(t, "a@example.com", uservo.RoleAdmin) }, role: text("admin"), active: flag(true)},
		{name: "the same role and deactivate", member: func(o office) user.User { return o.member(t, "a@example.com", uservo.RoleAdmin) }, role: text("admin"), active: flag(false)},
		{name: "deactivate an administrator", member: func(o office) user.User { return o.member(t, "a@example.com", uservo.RoleAdmin) }, active: flag(false)},
		{name: "lower an administrator", member: func(o office) user.User { return o.member(t, "a@example.com", uservo.RoleAdmin) }, role: text("viewer")},
		{name: "activate a viewer", member: func(o office) user.User { return o.deactivated(t, "v@example.com", uservo.RoleViewer) }, active: flag(true)},
		{name: "activate a maintainer", member: func(o office) user.User { return o.deactivated(t, "m@example.com", uservo.RoleMaintainer) }, active: flag(true)},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			office := newOffice(t)
			office.member(t, "keeps@example.com", uservo.RoleAdmin)
			member := tcase.member(office)

			require.NoError(t, office.changeBy(t, whoManagesPeople, member, tcase.role, tcase.active))
		})
	}
}
