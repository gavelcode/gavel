package main

import (
	"github.com/usegavel/gavel/core/authentication/infrastructure/organizationmembers"
	"github.com/usegavel/gavel/core/organization/application/adduser"
	"github.com/usegavel/gavel/core/organization/application/memberbyemail"
	"github.com/usegavel/gavel/core/organization/application/memberbyslug"
	orgprovision "github.com/usegavel/gavel/core/organization/application/tenant/provision"
	pgorg "github.com/usegavel/gavel/core/organization/infrastructure/postgres"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

func newMembers(dbConn *database.DB) *organizationmembers.Members {
	tenants := pgorg.NewTenantRepo(dbConn)
	users := pgorg.NewUserRepo(dbConn)
	return organizationmembers.New(
		adduser.NewHandler(tenants, users),
		memberbyemail.NewHandler(users),
		memberbyslug.NewHandler(tenants, users),
		orgprovision.NewHandler(pgorg.NewTenantProvisioner(dbConn)),
	)
}
