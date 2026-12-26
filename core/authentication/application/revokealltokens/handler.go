package revokealltokens

import (
	"context"
	"errors"
	"fmt"

	"github.com/usegavel/gavel/core/authentication/application/listmytokens"
	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/application/revoketoken"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
)

const pageSize = 100

type Handler struct {
	members members.Members
	lister  *listmytokens.Handler
	revoker *revoketoken.Handler
}

func NewHandler(organization members.Members, lister *listmytokens.Handler, revoker *revoketoken.Handler) *Handler {
	if organization == nil {
		panic("authentication/revokealltokens: members must not be nil")
	}
	if lister == nil {
		panic("authentication/revokealltokens: the lister of tokens must not be nil")
	}
	if revoker == nil {
		panic("authentication/revokealltokens: the revoker of a token must not be nil")
	}
	return &Handler{members: organization, lister: lister, revoker: revoker}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	member, err := h.members.ByID(ctx, cmd.UserID())
	if err != nil {
		return Result{}, fmt.Errorf("find the person whose tokens are revoked: %w", err)
	}
	if !member.TenantID.Equal(cmd.TenantID()) {
		return Result{}, fmt.Errorf("%w: %s is not of this organization", members.ErrMemberNotFound, cmd.UserID())
	}
	working, err := h.working(ctx, cmd)
	if err != nil {
		return Result{}, err
	}

	var result Result
	var failed []error
	for _, token := range working {
		revoke, err := revoketoken.NewCommand(token.ID, cmd.UserID().String(), cmd.OccurredAt())
		if err == nil {
			_, err = h.revoker.Execute(ctx, revoke)
		}
		if err != nil && !errors.Is(err, apitokenvo.ErrAlreadyRevoked) {
			failed = append(failed, fmt.Errorf("revoke token %q: %w", token.Name, err))
			result.NotRevoked = append(result.NotRevoked, NotRevoked{TokenID: token.ID, Name: token.Name})
			continue
		}
		result.Revoked++
	}
	if len(failed) > 0 {
		return result, fmt.Errorf("%w: %w", ErrSomeNotRevoked, errors.Join(failed...))
	}
	return result, nil
}

func (h *Handler) working(ctx context.Context, cmd Command) ([]listmytokens.TokenSummary, error) {
	var working []listmytokens.TokenSummary
	for offset := 0; ; offset += pageSize {
		query, err := listmytokens.NewQuery(cmd.UserID().String(), cmd.OccurredAt(), pageSize, offset)
		if err != nil {
			return nil, fmt.Errorf("build the query of the tokens of the person: %w", err)
		}
		page, err := h.lister.Execute(ctx, query)
		if err != nil {
			return nil, fmt.Errorf("list the tokens of the person: %w", err)
		}
		for _, token := range page.Tokens {
			if !token.IsRevoked && !token.IsExpired {
				working = append(working, token)
			}
		}
		if offset+pageSize >= page.Total {
			return working, nil
		}
	}
}
