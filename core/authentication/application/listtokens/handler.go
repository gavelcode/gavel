package listtokens

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/authentication/application/listmytokens"
	"github.com/usegavel/gavel/core/authentication/application/members"
)

type Handler struct {
	members members.Members
	lister  *listmytokens.Handler
}

func NewHandler(organization members.Members, lister *listmytokens.Handler) *Handler {
	if organization == nil {
		panic("authentication/listtokens: members must not be nil")
	}
	if lister == nil {
		panic("authentication/listtokens: the lister of tokens must not be nil")
	}
	return &Handler{members: organization, lister: lister}
}

func (h *Handler) Execute(ctx context.Context, query Query) (listmytokens.Result, error) {
	member, err := h.members.ByID(ctx, query.UserID())
	if err != nil {
		return listmytokens.Result{}, fmt.Errorf("find the person whose tokens are listed: %w", err)
	}
	if !member.TenantID.Equal(query.TenantID()) {
		return listmytokens.Result{}, fmt.Errorf("%w: %s is not of this organization", members.ErrMemberNotFound, query.UserID())
	}
	listed, err := listmytokens.NewQuery(query.UserID().String(), query.Now(), query.Limit(), query.Offset())
	if err != nil {
		return listmytokens.Result{}, fmt.Errorf("build the query of the tokens: %w", err)
	}
	result, err := h.lister.Execute(ctx, listed)
	if err != nil {
		return listmytokens.Result{}, fmt.Errorf("list the tokens of the person: %w", err)
	}
	return result, nil
}
