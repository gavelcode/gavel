package appintegration_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/login"
	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
)

func TestLoginDoesNotWriteTheUser(t *testing.T) {
	tenants := memorg.NewTenantRepository()
	users := memorg.NewUserRepository()
	credentials := memauth.NewPasswordCredentialRepository()
	hasher := memauth.NewFakeHasher()
	organization := organizationMembers(tenants, users)
	slug, err := tenantvo.NewSlug("acme")
	require.NoError(t, err)
	name, err := tenantvo.NewDisplayName("Acme")
	require.NoError(t, err)
	email, err := uservo.NewEmail("alice@example.com")
	require.NoError(t, err)
	person, err := uservo.NewDisplayName("Alice")
	require.NoError(t, err)
	created, err := organization.Provision(context.Background(), members.NewOrganization{
		Slug: slug, DisplayName: name, AdminEmail: email, AdminDisplayName: person, OccurredAt: testTime,
	})
	require.NoError(t, err)
	_, err = organization.Admit(context.Background(), created.Admin, testTime)
	require.NoError(t, err)
	authenticationtest.Credential(t, credentials, hasher, created.Admin.UserID, authenticationtest.MemberPassword, false, testTime)
	before, err := users.ByID(context.Background(), created.Admin.UserID)
	require.NoError(t, err)
	handler := login.NewHandler(context.Background(), organization, credentials, memauth.NewSessionRepository(), hasher, memauth.NewFakeSecretGenerator(), func() time.Time { return testTime })
	cmd, err := login.NewCommand("acme", "alice@example.com", authenticationtest.MemberPassword, testTime, 24*time.Hour)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	after, err := users.ByID(context.Background(), created.Admin.UserID)
	require.NoError(t, err)
	assert.Equal(t, before.Version(), after.Version(), "logging in must not write the user")
}
