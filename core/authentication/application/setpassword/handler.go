package setpassword

import (
	"context"
	"errors"
	"fmt"

	"github.com/usegavel/gavel/core/authentication/application/listmytokens"
	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/application/revokealltokens"
	"github.com/usegavel/gavel/core/authentication/application/revoketoken"
	"github.com/usegavel/gavel/core/authentication/application/temporarypassword"
	"github.com/usegavel/gavel/core/authentication/application/tokenstanding"
	"github.com/usegavel/gavel/core/authentication/domain/repositories"
	"github.com/usegavel/gavel/core/authentication/domain/services"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type Handler struct {
	members  members.Members
	giver    *temporarypassword.Giver
	revoker  *revokealltokens.Handler
	standing *tokenstanding.Handler
}

func NewHandler(
	organization members.Members, credentials repositories.PasswordCredentialRepository,
	sessions repositories.SessionRepository, hasher services.PasswordHasher,
	tokens repositories.APITokenRepository, finder listmytokens.Finder, origins tokenstanding.Finder,
) *Handler {
	if organization == nil {
		panic("authentication/setpassword: members must not be nil")
	}
	if tokens == nil {
		panic("authentication/setpassword: tokens repository must not be nil")
	}
	if finder == nil {
		panic("authentication/setpassword: the finder of tokens must not be nil")
	}
	if origins == nil {
		panic("authentication/setpassword: the finder of password origins must not be nil")
	}
	lister := listmytokens.NewHandler(finder)
	return &Handler{
		members:  organization,
		giver:    temporarypassword.NewGiver(organization, credentials, sessions, hasher),
		revoker:  revokealltokens.NewHandler(organization, lister, revoketoken.NewHandler(tokens)),
		standing: tokenstanding.NewHandler(organization, origins, lister),
	}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	slug, err := tenantvo.NewSlug(cmd.TenantSlug())
	if err != nil {
		return Result{}, fmt.Errorf("tenant: %w", err)
	}
	email, err := uservo.NewEmail(cmd.Email())
	if err != nil {
		return Result{}, fmt.Errorf("email: %w", err)
	}
	member, err := h.members.BySlugAndEmail(ctx, slug, email)
	if err != nil {
		return Result{}, fmt.Errorf("find the member whose password is set: %w", err)
	}
	given, giveErr := h.giver.Give(ctx, member, cmd.Temporary(), cmd.OccurredAt())
	if giveErr != nil && !given.Stored {
		return Result{}, fmt.Errorf("give the temporary password: %w", giveErr)
	}
	result := Result{UserID: member.UserID.String(), TenantID: member.TenantID.String(), Events: given.Events, PasswordStored: true}
	if giveErr != nil {
		giveErr = fmt.Errorf("finish giving the temporary password: %w", giveErr)
	}
	var revokeErr error
	if cmd.RevokeTokens() {
		revoked, err := h.revokeTokens(ctx, member, cmd)
		result.Revoked, result.NotRevoked, revokeErr = revoked.Revoked, revoked.NotRevoked, err
	}
	standing, err := h.tokenStanding(ctx, member, cmd)
	if err != nil {
		return result, errors.Join(giveErr, revokeErr, err)
	}
	result.Standing = standing
	result.StandingKnown = true
	return result, errors.Join(giveErr, revokeErr)
}

func (h *Handler) revokeTokens(ctx context.Context, member members.Member, cmd Command) (revokealltokens.Result, error) {
	revoke, err := revokealltokens.NewCommand(member.TenantID.String(), member.UserID.String(), cmd.OccurredAt())
	if err != nil {
		return revokealltokens.Result{}, fmt.Errorf("build the command to revoke the tokens: %w", err)
	}
	result, err := h.revoker.Execute(ctx, revoke)
	if err != nil {
		return result, fmt.Errorf("revoke the tokens of the person: %w", err)
	}
	return result, nil
}

func (h *Handler) tokenStanding(ctx context.Context, member members.Member, cmd Command) (tokenstanding.Result, error) {
	query, err := tokenstanding.NewQuery(member.UserID.String(), cmd.OccurredAt())
	if err != nil {
		return tokenstanding.Result{}, fmt.Errorf("build the query of the tokens of the person: %w", err)
	}
	result, err := h.standing.Execute(ctx, query)
	if err != nil {
		return tokenstanding.Result{}, fmt.Errorf("count the tokens that are left: %w", err)
	}
	return result, nil
}
