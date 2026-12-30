package firstadministrator

import (
	"context"
	"errors"
	"fmt"

	"github.com/usegavel/gavel/core/authentication/application/createuser"
	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/application/provisiontenant"
	"github.com/usegavel/gavel/core/authentication/application/unfinishedmember"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type Handler struct {
	members     members.Members
	finder      *unfinishedmember.Finder
	provision   *provisiontenant.Handler
	createAdmin *createuser.Handler
}

func NewHandler(
	organization members.Members, finder *unfinishedmember.Finder,
	provision *provisiontenant.Handler, createAdmin *createuser.Handler,
) *Handler {
	if organization == nil {
		panic("authentication/firstadministrator: members must not be nil")
	}
	if finder == nil {
		panic("authentication/firstadministrator: the finder of unfinished members must not be nil")
	}
	if provision == nil {
		panic("authentication/firstadministrator: the provisioning of organizations must not be nil")
	}
	if createAdmin == nil {
		panic("authentication/firstadministrator: the creation of people must not be nil")
	}
	return &Handler{members: organization, finder: finder, provision: provision, createAdmin: createAdmin}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	slug, err := tenantvo.NewSlug(cmd.Slug())
	if err != nil {
		return Result{}, fmt.Errorf("tenant slug: %w", err)
	}
	census, err := h.members.Population(ctx, slug)
	if errors.Is(err, members.ErrTenantNotFound) {
		return h.provisionOrganization(ctx, cmd)
	}
	if err != nil {
		return Result{}, fmt.Errorf("count the people of the first organization: %w", err)
	}
	if census.Members == 0 {
		return h.createAdministrator(ctx, cmd, census.TenantID, cmd.AdminDisplayName())
	}
	return h.completeAdministrator(ctx, cmd, slug, census.TenantID)
}

func (h *Handler) provisionOrganization(ctx context.Context, cmd Command) (Result, error) {
	provisionCmd, err := provisiontenant.NewCommand(
		cmd.Slug(), cmd.DisplayName(), cmd.AdminEmail(), cmd.AdminDisplayName(), cmd.AdminPassword(), cmd.OccurredAt())
	if err != nil {
		return Result{}, fmt.Errorf("provision the first organization: %w", err)
	}
	if _, err := h.provision.Execute(ctx, provisionCmd); err != nil {
		return Result{}, fmt.Errorf("provision the first organization: %w", err)
	}
	return Result{Seeded: true}, nil
}

func (h *Handler) completeAdministrator(ctx context.Context, cmd Command, slug tenantvo.Slug, tenantID tenantvo.TenantID) (Result, error) {
	email, err := uservo.NewEmail(cmd.AdminEmail())
	if err != nil {
		return Result{}, fmt.Errorf("first administrator email: %w", err)
	}
	unfinished, err := h.finder.InSlug(ctx, slug, unfinishedmember.Asked{Email: email, Role: uservo.RoleAdmin})
	if errors.Is(err, unfinishedmember.ErrNotUnfinished) || errors.Is(err, members.ErrMemberNotFound) ||
		errors.Is(err, unfinishedmember.ErrMemberWithoutPassword) {
		return Result{}, nil
	}
	if err != nil {
		return Result{}, fmt.Errorf("find the first administrator: %w", err)
	}
	return h.createAdministrator(ctx, cmd, tenantID, unfinished.DisplayName.String())
}

func (h *Handler) createAdministrator(ctx context.Context, cmd Command, tenantID tenantvo.TenantID, displayName string) (Result, error) {
	createCmd, err := createuser.NewCommand(
		tenantID.String(), cmd.AdminEmail(), displayName, uservo.RoleAdmin.String(), cmd.AdminPassword(), uservo.RoleAdmin.Permissions().Strings(), cmd.OccurredAt())
	if err != nil {
		return Result{}, fmt.Errorf("create the first administrator: %w", err)
	}
	if _, err := h.createAdmin.Execute(ctx, createCmd.ToComplete()); err != nil {
		return Result{}, fmt.Errorf("create the first administrator: %w", err)
	}
	return Result{Seeded: true}, nil
}
