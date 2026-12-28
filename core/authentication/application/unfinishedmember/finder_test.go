package unfinishedmember_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/application/unfinishedmember"
	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/organization/organizationtest"
	"github.com/usegavel/gavel/core/platform/domain/failure"
)

var testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

type scene struct {
	world  authenticationtest.World
	finder *unfinishedmember.Finder
}

func newScene(t *testing.T) scene {
	t.Helper()
	world := authenticationtest.NewWorld(t, testTime)
	return scene{world: world, finder: unfinishedmember.NewFinder(world.Members)}
}

func (stage scene) pending(t *testing.T, email, name string, role uservo.Role) user.User {
	t.Helper()
	created, err := user.NewPendingUser(stage.world.Tenant.ID(), organizationtest.UserEmail(t, email), organizationtest.UserDisplayName(t, name), role, testTime)
	require.NoError(t, err)
	created.ClearEvents()
	require.NoError(t, stage.world.Users.Save(context.Background(), created))
	return created
}

func asked(t *testing.T, email, name string, role uservo.Role) unfinishedmember.Asked {
	t.Helper()
	displayName := uservo.DisplayName{}
	if name != "" {
		displayName = organizationtest.UserDisplayName(t, name)
	}
	return unfinishedmember.Asked{Email: organizationtest.UserEmail(t, email), Role: role, DisplayName: displayName}
}

func TestInTenantFindsAMemberWhoWasLeftWithoutAPasswordWhenTheRoleAndTheNameAreTheOnesAsked(t *testing.T) {
	scene := newScene(t)
	pending := scene.pending(t, "alice@acme.test", "Alice", uservo.RoleViewer)

	found, err := scene.finder.InTenant(context.Background(), scene.world.Tenant.ID(), asked(t, "alice@acme.test", "Alice", uservo.RoleViewer))

	require.NoError(t, err)
	assert.Equal(t, pending.ID(), found.UserID)
}

func TestInTenantTakesWhateverNameWhenNoneIsAsked(t *testing.T) {
	scene := newScene(t)
	pending := scene.pending(t, "alice@acme.test", "Alice", uservo.RoleAdmin)

	found, err := scene.finder.InTenant(context.Background(), scene.world.Tenant.ID(), asked(t, "alice@acme.test", "", uservo.RoleAdmin))

	require.NoError(t, err)
	assert.Equal(t, pending.ID(), found.UserID)
	assert.Equal(t, "Alice", found.DisplayName)
}

func TestInTenantSaysWhatTheMemberIsWhenTheRoleOrTheNameAreOthers(t *testing.T) {
	for name, request := range map[string]unfinishedmember.Asked{
		"other role": asked(t, "alice@acme.test", "Alice", uservo.RoleAdmin),
		"other name": asked(t, "alice@acme.test", "Alicia", uservo.RoleViewer),
	} {
		t.Run(name, func(t *testing.T) {
			scene := newScene(t)
			scene.pending(t, "alice@acme.test", "Alice", uservo.RoleViewer)

			_, err := scene.finder.InTenant(context.Background(), scene.world.Tenant.ID(), request)

			require.ErrorIs(t, err, unfinishedmember.ErrMemberWithoutPassword)
			assert.Equal(t, failure.Conflict, failure.Of(err))
			var classified failure.Failure
			require.ErrorAs(t, err, &classified)
			assert.Equal(t, "a member with this email exists without a password, as viewer named Alice: repeat the request with that role and name to complete it", classified.Error())
		})
	}
}

func TestInTenantDoesNotTakeAMemberWhoIsComplete(t *testing.T) {
	scene := newScene(t)
	scene.world.Member(t, "alice@acme.test", uservo.RoleViewer, false)

	_, err := scene.finder.InTenant(context.Background(), scene.world.Tenant.ID(), asked(t, "alice@acme.test", "Alice", uservo.RoleViewer))

	require.ErrorIs(t, err, unfinishedmember.ErrNotUnfinished)
}

func TestInTenantSaysWhenThereIsNoSuchMember(t *testing.T) {
	scene := newScene(t)

	_, err := scene.finder.InTenant(context.Background(), scene.world.Tenant.ID(), asked(t, "nobody@acme.test", "Alice", uservo.RoleViewer))

	require.ErrorIs(t, err, members.ErrMemberNotFound)
}

func TestInSlugAppliesTheSameRule(t *testing.T) {
	scene := newScene(t)
	pending := scene.pending(t, "alice@acme.test", "Alice", uservo.RoleViewer)

	found, err := scene.finder.InSlug(context.Background(), scene.world.Tenant.Slug(), asked(t, "alice@acme.test", "Alice", uservo.RoleViewer))
	require.NoError(t, err)
	assert.Equal(t, pending.ID(), found.UserID)

	_, err = scene.finder.InSlug(context.Background(), scene.world.Tenant.Slug(), asked(t, "alice@acme.test", "Alicia", uservo.RoleViewer))
	require.ErrorIs(t, err, unfinishedmember.ErrMemberWithoutPassword)
}

func TestNewFinderPanicsOnNilMembers(t *testing.T) {
	assert.Panics(t, func() { unfinishedmember.NewFinder(nil) })
}
