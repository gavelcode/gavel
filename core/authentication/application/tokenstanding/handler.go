package tokenstanding

import (
	"context"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/authentication/application/listmytokens"
	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/domain/services"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
)

const pageSize = 100

type Handler struct {
	members members.Members
	origins Finder
	lister  *listmytokens.Handler
}

func NewHandler(organization members.Members, origins Finder, lister *listmytokens.Handler) *Handler {
	if organization == nil {
		panic("authentication/tokenstanding: members must not be nil")
	}
	if origins == nil {
		panic("authentication/tokenstanding: the finder of password origins must not be nil")
	}
	if lister == nil {
		panic("authentication/tokenstanding: the lister of tokens must not be nil")
	}
	return &Handler{members: organization, origins: origins, lister: lister}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	member, err := h.members.ByID(ctx, query.UserID())
	if err != nil {
		return Result{}, fmt.Errorf("find the person whose tokens are counted: %w", err)
	}
	origin, err := h.origins.PasswordOrigin(ctx, query.UserID())
	if err != nil {
		return Result{}, fmt.Errorf("find the password of the person whose tokens are counted: %w", err)
	}
	result := Result{Missing: Missing{
		PersonNotActive: !member.PersonActive, OrganizationNotActive: !member.OrganizationActive, PasswordToChange: origin.MustBeChanged(),
	}}
	for offset := 0; ; offset += pageSize {
		listing, err := listmytokens.NewQuery(query.UserID().String(), query.At(), pageSize, offset)
		if err != nil {
			return Result{}, fmt.Errorf("build the query of the tokens of the person: %w", err)
		}
		page, err := h.lister.Execute(ctx, listing)
		if err != nil {
			return Result{}, fmt.Errorf("list the tokens of the person: %w", err)
		}
		for _, summary := range page.Tokens {
			validity := apitokenvo.NewValidity(expiryOf(summary), summary.IsRevoked)
			switch services.AdmitToken(member.Admitted, origin, validity, query.At()) {
			case services.Admitted:
				result.Working = append(result.Working, summary)
			case services.ChangePasswordOnly:
				result.OnHold = append(result.OnHold, summary)
			case services.Refused:
				if !summary.IsRevoked && !summary.IsExpired {
					result.Refused = append(result.Refused, summary)
				}
			}
		}
		if offset+pageSize >= page.Total {
			return result, nil
		}
	}
}

func expiryOf(summary listmytokens.TokenSummary) time.Time {
	if summary.ExpiresAt == nil {
		return time.Time{}
	}
	return *summary.ExpiresAt
}
