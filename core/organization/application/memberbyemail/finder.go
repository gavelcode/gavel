package memberbyemail

import (
	"context"

	"github.com/usegavel/gavel/core/organization/application/memberview"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type Finder interface {
	ByTenantAndEmail(ctx context.Context, tenantID tenantvo.TenantID, email uservo.Email) (memberview.Member, error)
}
