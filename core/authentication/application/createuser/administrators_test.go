package createuser_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/createuser"
	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/organization/organizationtest"
	"github.com/usegavel/gavel/core/platform/application/apperr"
)

var whoManagesPeople = uservo.NewPermissions(uservo.PermissionManagePeople, uservo.PermissionManageOwnCredentials)

func (s *setup) commandBy(t *testing.T, asker uservo.Permissions, email, role string) createuser.Command {
	t.Helper()
	cmd, err := createuser.NewCommand(s.tenantID.String(), email, "Alice", role, "hunter22", asker.Strings(), testTime)
	require.NoError(t, err)
	return cmd
}

func (s *setup) pendingMember(t *testing.T, email, name string, role uservo.Role) {
	t.Helper()
	_, err := s.fake.Add(context.Background(), members.NewMember{
		TenantID: s.tenantID, Email: organizationtest.UserEmail(t, email),
		DisplayName: organizationtest.UserDisplayName(t, name), Role: role, OccurredAt: testTime,
	})
	require.NoError(t, err)
}

func (s *setup) unfinished(t *testing.T, email string) bool {
	t.Helper()
	stored, err := s.fake.ByTenantAndEmail(context.Background(), s.tenantID, organizationtest.UserEmail(t, email))
	require.NoError(t, err)
	_, credentialErr := s.credentials.ByUserID(context.Background(), stored.UserID)
	return stored.Pending && assert.ErrorIs(t, credentialErr, passwordcredential.ErrNotFound)
}

func TestExecuteDoesNotMakeAnAdministratorForWhoMayNotBeforeWritingAnything(t *testing.T) {
	for _, role := range []string{"admin", "Admin", " admin ", "ADMIN"} {
		t.Run(role, func(t *testing.T) {
			world := newSetup(t)

			_, err := world.handler.Execute(context.Background(), world.commandBy(t, whoManagesPeople, "alice@example.com", role))

			require.ErrorIs(t, err, uservo.ErrNotAllowedToMakeAdministrators)
			assert.Equal(t, apperr.Forbidden, apperr.Of(err))
			assert.Equal(t, 0, world.population(t))
			assert.Equal(t, 0, world.hasher.hashes)
		})
	}
}

func TestExecuteDoesNotCompleteAnUnfinishedAdministratorForWhoMayNot(t *testing.T) {
	world := newSetup(t)
	world.pendingMember(t, "alice@example.com", "Alice", uservo.RoleAdmin)

	_, err := world.handler.Execute(context.Background(), world.commandBy(t, whoManagesPeople, "alice@example.com", "admin"))

	require.ErrorIs(t, err, uservo.ErrNotAllowedToMakeAdministrators)
	assert.Equal(t, 0, world.hasher.hashes)
	assert.Equal(t, 1, world.population(t))
	assert.True(t, world.unfinished(t, "alice@example.com"))
}

func TestExecuteCreatesWhatWhoManagesPeopleMayAndAnAdministratorMakesAdministrators(t *testing.T) {
	world := newSetup(t)

	viewer, err := world.handler.Execute(context.Background(), world.commandBy(t, whoManagesPeople, "viewer@example.com", "viewer"))
	require.NoError(t, err)
	maintainer, err := world.handler.Execute(context.Background(), world.commandBy(t, whoManagesPeople, "maintainer@example.com", "maintainer"))
	require.NoError(t, err)
	admin, err := world.handler.Execute(context.Background(), world.commandBy(t, uservo.RoleAdmin.Permissions(), "admin@example.com", "admin"))
	require.NoError(t, err)

	assert.Equal(t, "viewer", viewer.Role)
	assert.Equal(t, "maintainer", maintainer.Role)
	assert.Equal(t, "admin", admin.Role)
	assert.Equal(t, 3, world.population(t))
}
