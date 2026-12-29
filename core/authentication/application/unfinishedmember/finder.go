package unfinishedmember

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/authentication/application/members"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type Asked struct {
	Email       uservo.Email
	Role        uservo.Role
	DisplayName uservo.DisplayName
}

type Finder struct {
	members members.Members
}

func NewFinder(organization members.Members) *Finder {
	if organization == nil {
		panic("authentication/unfinishedmember: members must not be nil")
	}
	return &Finder{members: organization}
}

func (f *Finder) InTenant(ctx context.Context, tenantID tenantvo.TenantID, asked Asked) (members.Member, error) {
	existing, err := f.members.ByTenantAndEmail(ctx, tenantID, asked.Email)
	if err != nil {
		return members.Member{}, fmt.Errorf("find the member that a repeated request completes: %w", err)
	}
	return judge(existing, asked)
}

func (f *Finder) InSlug(ctx context.Context, slug tenantvo.Slug, asked Asked) (members.Member, error) {
	existing, err := f.members.BySlugAndEmail(ctx, slug, asked.Email)
	if err != nil {
		return members.Member{}, fmt.Errorf("find the member that a repeated request completes: %w", err)
	}
	return judge(existing, asked)
}

func judge(existing members.Member, asked Asked) (members.Member, error) {
	if !existing.Pending {
		return members.Member{}, ErrNotUnfinished
	}
	otherName := !asked.DisplayName.IsZero() && !existing.DisplayName.Equal(asked.DisplayName)
	if !existing.Role.Equal(asked.Role) || otherName {
		return members.Member{}, &memberWithoutPasswordError{role: existing.Role.String(), name: existing.DisplayName.String()}
	}
	return existing, nil
}
