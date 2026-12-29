package listmytokens

import (
	"context"
	"fmt"

	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
)

type Handler struct {
	finder Finder
}

func NewHandler(finder Finder) *Handler {
	if finder == nil {
		panic("authentication/listmytokens: finder must not be nil")
	}
	return &Handler{finder: finder}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	records, total, err := h.finder.ListOfUser(ctx, query.UserID(), query.Limit(), query.Offset())
	if err != nil {
		return Result{}, fmt.Errorf("list the tokens of the user: %w", err)
	}

	out := make([]TokenSummary, 0, len(records))
	for _, record := range records {
		validity := apitokenvo.NewValidity(record.ExpiresAt, record.Revoked)
		summary := TokenSummary{
			ID:        record.ID,
			Name:      record.Name,
			Prefix:    record.Prefix,
			Scopes:    record.Scopes,
			CreatedAt: record.CreatedAt,
			IsRevoked: record.Revoked,
			IsExpired: validity.PastEnd(query.Now()),
			HasEnded:  validity.HasEnded(query.Now()),
		}
		if !record.LastUsedAt.IsZero() {
			lastUsed := record.LastUsedAt
			summary.LastUsedAt = &lastUsed
		}
		if !record.ExpiresAt.IsZero() {
			expires := record.ExpiresAt
			summary.ExpiresAt = &expires
		}
		out = append(out, summary)
	}
	return Result{Tokens: out, Total: total}, nil
}
