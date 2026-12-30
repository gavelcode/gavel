package createuser

import (
	"context"
	"errors"
	"fmt"

	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/application/temporarypassword"
	"github.com/usegavel/gavel/core/authentication/application/unfinishedmember"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type Handler struct {
	members members.Members
	finder  *unfinishedmember.Finder
	giver   *temporarypassword.Giver
}

func NewHandler(organization members.Members, finder *unfinishedmember.Finder, giver *temporarypassword.Giver) *Handler {
	if organization == nil {
		panic("authentication/createuser: members must not be nil")
	}
	if finder == nil {
		panic("authentication/createuser: the finder of unfinished members must not be nil")
	}
	if giver == nil {
		panic("authentication/createuser: the giver of passwords must not be nil")
	}
	return &Handler{members: organization, finder: finder, giver: giver}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	email, err := uservo.NewEmail(cmd.Email())
	if err != nil {
		return Result{}, fmt.Errorf("email: %w", err)
	}
	role, err := uservo.NewRole(cmd.Role())
	if err != nil {
		return Result{}, fmt.Errorf("role: %w", err)
	}
	if err := role.CheckGivenBy(cmd.Asker()); err != nil {
		return Result{}, fmt.Errorf("give the role: %w", err)
	}
	displayName, err := uservo.NewDisplayName(cmd.DisplayName())
	if err != nil {
		return Result{}, fmt.Errorf("new user: %w", err)
	}

	added, err := h.members.Add(ctx, members.NewMember{
		TenantID: cmd.TenantID(), Email: email, DisplayName: displayName, Role: role, OccurredAt: cmd.OccurredAt(),
	})
	member := added.Member
	if errors.Is(err, members.ErrEmailTaken) {
		taken := err
		member, err = h.finder.InTenant(ctx, cmd.TenantID(), unfinishedmember.Asked{Email: email, Role: role, DisplayName: displayName})
		if errors.Is(err, unfinishedmember.ErrNotUnfinished) {
			err = taken
		}
	}
	if err != nil {
		return Result{}, err
	}

	give := h.giver.Claim
	if cmd.Completing() {
		give = h.giver.Give
	}
	given, err := give(ctx, member, cmd.Password(), cmd.OccurredAt())
	if err != nil {
		return Result{}, fmt.Errorf("give the password to the new member: %w", err)
	}
	return Result{
		UserID:      member.UserID.String(),
		TenantID:    member.TenantID.String(),
		Email:       member.Email.String(),
		DisplayName: member.DisplayName.String(),
		Role:        member.Role.String(),
		Events:      append(added.Events, given.Events...),
	}, nil
}
