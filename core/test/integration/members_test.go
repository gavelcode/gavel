package appintegration_test

import (
	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/infrastructure/organizationmembers"
	"github.com/usegavel/gavel/core/organization/application/adduser"
	"github.com/usegavel/gavel/core/organization/application/admituser"
	"github.com/usegavel/gavel/core/organization/application/memberbyemail"
	"github.com/usegavel/gavel/core/organization/application/memberbyid"
	"github.com/usegavel/gavel/core/organization/application/memberbyslug"
	"github.com/usegavel/gavel/core/organization/application/population"
	"github.com/usegavel/gavel/core/organization/application/tenant/provision"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
)

func organizationMembers(tenants *memorg.TenantRepository, users *memorg.UserRepository) members.Members {
	lookup := memorg.NewMemberLookup(tenants, users)
	return organizationmembers.New(
		adduser.NewHandler(tenants, users),
		memberbyemail.NewHandler(lookup),
		memberbyid.NewHandler(lookup),
		memberbyslug.NewHandler(lookup),
		provision.NewHandler(memorg.NewProvisioner(tenants, users)),
		admituser.NewHandler(users),
		population.NewHandler(lookup),
	)
}
