package authenticationtest

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	authrepos "github.com/usegavel/gavel/core/authentication/domain/repositories"
	"github.com/usegavel/gavel/core/authentication/domain/services"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	"github.com/usegavel/gavel/core/authentication/infrastructure/organizationmembers"
	"github.com/usegavel/gavel/core/organization/application/adduser"
	"github.com/usegavel/gavel/core/organization/application/memberbyemail"
	"github.com/usegavel/gavel/core/organization/application/memberbyid"
	"github.com/usegavel/gavel/core/organization/application/memberbyslug"
	"github.com/usegavel/gavel/core/organization/application/tenant/provision"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
)

func APITokenName(tb testing.TB, value string) apitokenvo.Name {
	tb.Helper()
	name, err := apitokenvo.NewName(value)
	require.NoError(tb, err)
	return name
}

func Members(tenants *memorg.TenantRepository, users *memorg.UserRepository) members.Members {
	return organizationmembers.New(
		adduser.NewHandler(tenants, users),
		memberbyemail.NewHandler(tenants, users),
		memberbyid.NewHandler(tenants, users),
		memberbyslug.NewHandler(tenants, users),
		provision.NewHandler(memorg.NewProvisioner(tenants, users)),
	)
}

func Password(tb testing.TB, raw string) password.Password {
	tb.Helper()
	chosen, err := password.NewPassword(raw)
	require.NoError(tb, err)
	return chosen
}

func Credential(
	tb testing.TB, credentials authrepos.PasswordCredentialRepository, hasher services.PasswordHasher,
	userID uservo.UserID, plain string, mustChange bool, at time.Time,
) passwordcredential.PasswordCredential {
	tb.Helper()
	hash, err := hasher.Hash(context.Background(), Password(tb, plain))
	require.NoError(tb, err)
	credential, err := passwordcredential.NewPasswordCredential(userID, hash, mustChange, at)
	require.NoError(tb, err)
	require.NoError(tb, credentials.Save(context.Background(), credential))
	saved, err := credentials.ByUserID(context.Background(), userID)
	require.NoError(tb, err)
	return saved
}
