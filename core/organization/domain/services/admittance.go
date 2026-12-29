package services

import (
	"github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/admittance"
)

func AdmittanceOf(home tenant.Tenant, member user.User) admittance.Admittance {
	return admittance.New(home.ID(), home.Status(), home.ActiveSince(), member.TenantID(), member.IsActive(), member.ActiveSince())
}
