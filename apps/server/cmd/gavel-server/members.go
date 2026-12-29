package main

import (
	"crypto/rand"

	authcreateuser "github.com/usegavel/gavel/core/authentication/application/createuser"
	"github.com/usegavel/gavel/core/authentication/application/firstadministrator"
	"github.com/usegavel/gavel/core/authentication/application/members"
	tenantprovision "github.com/usegavel/gavel/core/authentication/application/provisiontenant"
	"github.com/usegavel/gavel/core/authentication/application/temporarypassword"
	"github.com/usegavel/gavel/core/authentication/application/unfinishedmember"
	"github.com/usegavel/gavel/core/authentication/infrastructure/argon2"
	"github.com/usegavel/gavel/core/authentication/infrastructure/organizationmembers"
	pgauth "github.com/usegavel/gavel/core/authentication/infrastructure/postgres"
	"github.com/usegavel/gavel/core/organization/application/adduser"
	"github.com/usegavel/gavel/core/organization/application/admituser"
	"github.com/usegavel/gavel/core/organization/application/memberbyemail"
	"github.com/usegavel/gavel/core/organization/application/memberbyid"
	"github.com/usegavel/gavel/core/organization/application/memberbyslug"
	"github.com/usegavel/gavel/core/organization/application/population"
	orgprovision "github.com/usegavel/gavel/core/organization/application/tenant/provision"
	pgorg "github.com/usegavel/gavel/core/organization/infrastructure/postgres"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

func newMembers(dbConn *database.DB) *organizationmembers.Members {
	tenants := pgorg.NewTenantRepo(dbConn)
	users := pgorg.NewUserRepo(dbConn)
	lookup := pgorg.NewMemberLookup(dbConn)
	return organizationmembers.New(
		adduser.NewHandler(tenants, users),
		memberbyemail.NewHandler(lookup),
		memberbyid.NewHandler(lookup),
		memberbyslug.NewHandler(lookup),
		orgprovision.NewHandler(pgorg.NewTenantProvisioner(dbConn)),
		admituser.NewHandler(users),
		population.NewHandler(lookup),
	)
}

func newPasswordGiver(dbConn *database.DB, organization members.Members) *temporarypassword.Giver {
	return temporarypassword.NewGiver(
		organization, pgauth.NewPasswordCredentialRepo(dbConn), pgauth.NewSessionRepo(dbConn), argon2.New(rand.Reader))
}

func newProvisioning(dbConn *database.DB) *tenantprovision.Handler {
	organization := newMembers(dbConn)
	return tenantprovision.NewHandler(organization, unfinishedmember.NewFinder(organization), newPasswordGiver(dbConn, organization))
}

func newCreateUser(dbConn *database.DB) *authcreateuser.Handler {
	organization := newMembers(dbConn)
	return authcreateuser.NewHandler(organization, unfinishedmember.NewFinder(organization), newPasswordGiver(dbConn, organization))
}

func newFirstAdministrator(dbConn *database.DB) *firstadministrator.Handler {
	organization := newMembers(dbConn)
	return firstadministrator.NewHandler(
		organization, unfinishedmember.NewFinder(organization), newProvisioning(dbConn), newCreateUser(dbConn))
}
