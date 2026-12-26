package members

import (
	"context"
	"time"

	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type Member struct {
	UserID      uservo.UserID
	TenantID    tenantvo.TenantID
	Email       uservo.Email
	DisplayName string
	Role        uservo.Role
	Admitted    bool
	ActiveSince time.Time
}

type NewMember struct {
	TenantID    tenantvo.TenantID
	Email       uservo.Email
	DisplayName uservo.DisplayName
	Role        uservo.Role
	OccurredAt  time.Time
}

type NewOrganization struct {
	Slug             tenantvo.Slug
	DisplayName      tenantvo.DisplayName
	AdminEmail       uservo.Email
	AdminDisplayName uservo.DisplayName
	OccurredAt       time.Time
}

type Organization struct {
	TenantID tenantvo.TenantID
	Admin    Member
}

type Members interface {
	Add(ctx context.Context, member NewMember) (Member, error)
	ByTenantAndEmail(ctx context.Context, tenantID tenantvo.TenantID, email uservo.Email) (Member, error)
	ByID(ctx context.Context, userID uservo.UserID) (Member, error)
	BySlugAndEmail(ctx context.Context, slug tenantvo.Slug, email uservo.Email) (Member, error)
	Provision(ctx context.Context, organization NewOrganization) (Organization, error)
}
