package servertest

import (
	"crypto/rand"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	"github.com/usegavel/gavel/core/authentication/infrastructure/argon2"
	pgauth "github.com/usegavel/gavel/core/authentication/infrastructure/postgres"
	"github.com/usegavel/gavel/core/organization/application/admituser"
	tenantprovision "github.com/usegavel/gavel/core/organization/application/tenant/provision"
	useragg "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/organization/infrastructure/bootstrap"
	pgorg "github.com/usegavel/gavel/core/organization/infrastructure/postgres"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
)

const SeedAdminPassword = "changeme"

var seedTime = time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)

func SeededDB(t *testing.T) *database.DB {
	t.Helper()
	pool := testkit.TestDB(t)
	ctx := t.Context()
	cmd, err := tenantprovision.NewCommand(
		bootstrap.DefaultTenantSlug, bootstrap.DefaultTenantDisplayName, bootstrap.DefaultAdminEmail,
		bootstrap.DefaultAdminDisplayName, seedTime)
	require.NoError(t, err)
	provisioned, err := tenantprovision.NewHandler(pgorg.NewTenantProvisioner(pool)).Execute(ctx, cmd)
	require.NoError(t, err)
	adminID, err := useragg.ParseUserID(provisioned.AdminUserID)
	require.NoError(t, err)
	plain, err := password.NewPassword(SeedAdminPassword)
	require.NoError(t, err)
	hash, err := argon2.New(rand.Reader).Hash(ctx, plain)
	require.NoError(t, err)
	credential, err := passwordcredential.NewTemporaryPasswordCredential(adminID, hash, seedTime)
	require.NoError(t, err)
	require.NoError(t, pgauth.NewPasswordCredentialRepo(pool).Save(ctx, credential))
	admit, err := admituser.NewCommand(provisioned.TenantID, provisioned.AdminUserID, seedTime)
	require.NoError(t, err)
	_, err = admituser.NewHandler(pgorg.NewUserRepo(pool)).Execute(ctx, admit)
	require.NoError(t, err)
	return pool
}
