package user_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/organization/organizationtest"
	"github.com/usegavel/gavel/core/platform/domain/failure"
)

var testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

func mustTenantID(t *testing.T) tenant.TenantID {
	t.Helper()
	return tenant.NewTenantID(uuid.New())
}

func mustEmail(t *testing.T, raw string) uservo.Email {
	t.Helper()
	e, err := uservo.NewEmail(raw)
	require.NoError(t, err)
	return e
}

type newUserInput struct {
	tenantID    tenant.TenantID
	email       uservo.Email
	displayName string
	role        uservo.Role
	createdAt   time.Time
}

func validUserInput(t *testing.T) newUserInput {
	t.Helper()
	return newUserInput{
		tenantID:    mustTenantID(t),
		email:       mustEmail(t, "alice@example.com"),
		displayName: "Alice",
		role:        uservo.RoleAdmin,
		createdAt:   testTime,
	}
}

func TestNewUser(t *testing.T) {
	input := validUserInput(t)
	usr, err := user.NewUser(input.tenantID, input.email, organizationtest.UserDisplayName(t, input.displayName), input.role, input.createdAt)
	require.NoError(t, err)

	assert.True(t, input.tenantID.Equal(usr.TenantID()))
	assert.True(t, input.email.Equal(usr.Email()))
	assert.Equal(t, input.displayName, usr.DisplayName())
	assert.True(t, input.role.Equal(usr.Role()))
	assert.True(t, usr.IsActive())
	assert.Equal(t, input.createdAt, usr.CreatedAt())
	assert.Equal(t, 0, usr.Version(), "a user that was never stored has no version")
}

func TestNewUserRejectsInvalidInputs(t *testing.T) {
	input := validUserInput(t)

	cases := []struct {
		name  string
		patch func(*newUserInput)
	}{
		{name: "empty display name", patch: func(p *newUserInput) { p.displayName = "  " }},
		{name: "zero createdAt", patch: func(p *newUserInput) { p.createdAt = time.Time{} }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bad := input
			tc.patch(&bad)
			displayName, nameErr := uservo.NewDisplayName(bad.displayName)
			if nameErr != nil {
				require.ErrorIs(t, nameErr, uservo.ErrInvalidUser)
			}
			_, err := user.NewUser(bad.tenantID, bad.email, displayName, bad.role, bad.createdAt)
			require.Error(t, err)
			assert.ErrorIs(t, err, uservo.ErrInvalidUser)
		})
	}
}

func TestNewUserRecordsUserCreatedEvent(t *testing.T) {
	input := validUserInput(t)
	usr, err := user.NewUser(input.tenantID, input.email, organizationtest.UserDisplayName(t, input.displayName), input.role, input.createdAt)
	require.NoError(t, err)

	events := usr.Events()
	require.Len(t, events, 1)
	created, ok := events[0].(user.UserCreated)
	require.True(t, ok)
	assert.True(t, created.UserID().Equal(usr.ID()))
	assert.True(t, created.TenantID().Equal(input.tenantID))
	assert.True(t, created.Email().Equal(input.email))
	assert.True(t, created.Role().Equal(input.role))
	assert.Equal(t, input.createdAt, created.OccurredAt())
}

func TestReconstituteUser(t *testing.T) {
	id := uservo.NewUserID(uuid.New())
	input := validUserInput(t)

	usr, err := user.ReconstituteUser(id, input.tenantID, input.email, input.displayName, input.role, true, false, input.createdAt, input.createdAt.Add(time.Hour), 3)
	require.NoError(t, err)
	assert.True(t, id.Equal(usr.ID()))
	assert.True(t, usr.IsActive())
	assert.Equal(t, 3, usr.Version())
	assert.Equal(t, input.createdAt.Add(time.Hour), usr.ActiveSince())
	assert.Empty(t, usr.Events())
}

func TestReconstituteUserRefusesAZeroActiveSince(t *testing.T) {
	input := validUserInput(t)

	_, err := user.ReconstituteUser(uservo.NewUserID(uuid.New()), input.tenantID, input.email, input.displayName, input.role, true, false, input.createdAt, time.Time{}, 1)

	require.ErrorIs(t, err, uservo.ErrInvalidUser)
}

func TestANewUserIsActiveSinceTheyWereCreated(t *testing.T) {
	member := memberWith(t, uservo.RoleViewer)

	assert.Equal(t, member.CreatedAt(), member.ActiveSince())
}

func TestReconstituteUserRejectsInvalidInputs(t *testing.T) {
	id := uservo.NewUserID(uuid.New())
	input := validUserInput(t)

	_, err := user.ReconstituteUser(id, input.tenantID, input.email, "  ", input.role, true, false, input.createdAt, input.createdAt, 1)
	require.Error(t, err)
	assert.ErrorIs(t, err, uservo.ErrInvalidUser)
}

func TestUserDeactivateRejectsZeroTimestamp(t *testing.T) {
	input := validUserInput(t)
	usr, err := user.NewUser(input.tenantID, input.email, organizationtest.UserDisplayName(t, input.displayName), input.role, input.createdAt)
	require.NoError(t, err)

	err = usr.Deactivate(otherAdministrators(t, 1), time.Time{})
	require.Error(t, err)
	assert.ErrorIs(t, err, uservo.ErrInvalidUser)
}

func TestUserDeactivate(t *testing.T) {
	input := validUserInput(t)
	usr, err := user.NewUser(input.tenantID, input.email, organizationtest.UserDisplayName(t, input.displayName), input.role, input.createdAt)
	require.NoError(t, err)
	usr.ClearEvents()

	eventTime := testTime.Add(time.Hour)
	err = usr.Deactivate(otherAdministrators(t, 1), eventTime)
	require.NoError(t, err)
	assert.False(t, usr.IsActive())

	events := usr.Events()
	require.Len(t, events, 1)
	deactivated, ok := events[0].(user.UserDeactivated)
	require.True(t, ok)
	assert.True(t, deactivated.UserID().Equal(usr.ID()))
	assert.Equal(t, eventTime, deactivated.OccurredAt())

	err = usr.Deactivate(otherAdministrators(t, 1), eventTime.Add(time.Hour))
	require.Error(t, err, "Deactivate on already-inactive user must be rejected")
	assert.ErrorIs(t, err, uservo.ErrInvalidUser)
}

func TestReconstituteUserRejectsAVersionBelowOne(t *testing.T) {
	input := validUserInput(t)
	for _, version := range []int{0, -1} {
		_, err := user.ReconstituteUser(uservo.NewUserID(uuid.New()), input.tenantID, input.email, input.displayName, input.role, true, false, input.createdAt, input.createdAt, version)
		require.ErrorIs(t, err, uservo.ErrInvalidUser, "version %d", version)
	}
}

func TestUserChangeEmail(t *testing.T) {
	input := validUserInput(t)
	usr, err := user.NewUser(input.tenantID, input.email, organizationtest.UserDisplayName(t, input.displayName), input.role, input.createdAt)
	require.NoError(t, err)
	usr.ClearEvents()
	next := mustEmail(t, "alice@corp.example")
	changedAt := testTime.Add(time.Hour)

	require.NoError(t, usr.ChangeEmail(next, changedAt))

	assert.True(t, next.Equal(usr.Email()))
	events := usr.Events()
	require.Len(t, events, 1)
	changed, ok := events[0].(user.UserEmailChanged)
	require.True(t, ok, "got %T", events[0])
	assert.True(t, changed.UserID().Equal(usr.ID()))
	assert.True(t, changed.Previous().Equal(input.email))
	assert.True(t, changed.Email().Equal(next))
	assert.Equal(t, changedAt, changed.OccurredAt())
	assert.Equal(t, user.EventNameUserEmailChanged, changed.EventName())
}

func TestUserChangeEmailToTheSameOneRecordsNothing(t *testing.T) {
	input := validUserInput(t)
	usr, err := user.NewUser(input.tenantID, input.email, organizationtest.UserDisplayName(t, input.displayName), input.role, input.createdAt)
	require.NoError(t, err)
	usr.ClearEvents()

	require.NoError(t, usr.ChangeEmail(input.email, testTime.Add(time.Hour)))

	assert.Empty(t, usr.Events())
}

func TestUserChangeEmailRefusesWhatIsNotAnEmailOrAMoment(t *testing.T) {
	input := validUserInput(t)
	usr, err := user.NewUser(input.tenantID, input.email, organizationtest.UserDisplayName(t, input.displayName), input.role, input.createdAt)
	require.NoError(t, err)

	require.ErrorIs(t, usr.ChangeEmail(uservo.Email{}, testTime), uservo.ErrInvalidUser)
	require.ErrorIs(t, usr.ChangeEmail(mustEmail(t, "other@example.com"), time.Time{}), uservo.ErrInvalidUser)
	assert.True(t, input.email.Equal(usr.Email()))
}

func pendingMember(t *testing.T, role uservo.Role) user.User {
	t.Helper()
	input := validUserInput(t)
	pending, err := user.NewPendingUser(input.tenantID, input.email, organizationtest.UserDisplayName(t, input.displayName), role, input.createdAt)
	require.NoError(t, err)
	return pending
}

func TestANewPendingUserCannotEnterYetAndSaysSo(t *testing.T) {
	pending := pendingMember(t, uservo.RoleAdmin)

	assert.False(t, pending.IsActive())
	assert.True(t, pending.IsPending())
	events := pending.Events()
	require.Len(t, events, 1)
	_, created := events[0].(user.UserCreated)
	assert.True(t, created, "got %T", events[0])
}

func TestAPendingAdministratorIsNotTheAdministratorTheOrganizationNeeds(t *testing.T) {
	pending := pendingMember(t, uservo.RoleAdmin)

	require.NoError(t, pending.ChangeRole(uservo.RoleViewer, organizationtest.OtherAdministrators(t, 0), testTime.Add(time.Hour)))
}

func TestAdmittingAPendingUserMakesThemActiveFromThatMoment(t *testing.T) {
	pending := pendingMember(t, uservo.RoleViewer)
	pending.ClearEvents()
	admittedAt := testTime.Add(time.Hour)

	require.NoError(t, pending.Admit(admittedAt))

	assert.True(t, pending.IsActive())
	assert.False(t, pending.IsPending())
	assert.Equal(t, admittedAt, pending.ActiveSince())
	events := pending.Events()
	require.Len(t, events, 1)
	admitted, ok := events[0].(user.UserActivated)
	require.True(t, ok, "got %T", events[0])
	assert.True(t, admitted.UserID().Equal(pending.ID()))
	assert.Equal(t, user.EventNameUserActivated, admitted.EventName())
}

func TestAdmittingSomebodyWhoIsNotPendingChangesNothing(t *testing.T) {
	active := memberWith(t, uservo.RoleViewer)
	active.ClearEvents()

	require.NoError(t, active.Admit(testTime.Add(time.Hour)))

	assert.Equal(t, active.CreatedAt(), active.ActiveSince())
	assert.Empty(t, active.Events())
}

func TestAPendingUserIsNotActivatedAgainByWhoManagesPeople(t *testing.T) {
	pending := pendingMember(t, uservo.RoleViewer)

	err := pending.Reactivate(testTime.Add(time.Hour))

	require.ErrorIs(t, err, user.ErrNoPasswordYet)
	assert.Equal(t, failure.Conflict, failure.Of(err))
	assert.Equal(t, "this person has no password yet: give them a temporary one, and they become active", err.Error())
	assert.False(t, pending.IsActive())
}

func TestReconstituteUserKeepsThatTheyAreStillPending(t *testing.T) {
	input := validUserInput(t)

	usr, err := user.ReconstituteUser(uservo.NewUserID(uuid.New()), input.tenantID, input.email, input.displayName, input.role, false, true, input.createdAt, input.createdAt, 1)

	require.NoError(t, err)
	assert.True(t, usr.IsPending())
	assert.False(t, usr.IsActive())
}

func TestReconstituteUserRefusesAPendingUserWhoIsActive(t *testing.T) {
	input := validUserInput(t)

	_, err := user.ReconstituteUser(uservo.NewUserID(uuid.New()), input.tenantID, input.email, input.displayName, input.role, true, true, input.createdAt, input.createdAt, 1)

	require.ErrorIs(t, err, uservo.ErrInvalidUser)
}
