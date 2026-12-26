package repositories

import (
	"context"

	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type UserRepository interface {
	Save(ctx context.Context, u user.User) error
	ByID(ctx context.Context, id uservo.UserID) (user.User, error)
	ByEmail(ctx context.Context, tenantID tenant.TenantID, email uservo.Email) (user.User, error)
	CountByTenant(ctx context.Context, tenantID tenant.TenantID) (int, error)
	ChangeMember(ctx context.Context, tenantID tenant.TenantID, userID uservo.UserID, change func(member *user.User, others uservo.OtherAdministrators) error) error
}
