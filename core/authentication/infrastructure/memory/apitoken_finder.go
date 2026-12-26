package memory

import (
	"context"
	"sort"

	"github.com/usegavel/gavel/core/authentication/application/listmytokens"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/apitoken"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

var _ listmytokens.Finder = (*APITokenFinder)(nil)

type APITokenFinder struct {
	tokens *APITokenRepository
}

func NewAPITokenFinder(tokens *APITokenRepository) *APITokenFinder {
	return &APITokenFinder{tokens: tokens}
}

func (f *APITokenFinder) ListOfUser(_ context.Context, userID user.UserID, limit, offset int) ([]listmytokens.TokenRecord, int, error) {
	f.tokens.mu.RLock()
	owned := make([]apitoken.APIToken, 0, len(f.tokens.byID))
	for _, token := range f.tokens.byID {
		if token.UserID().Equal(userID) {
			owned = append(owned, token)
		}
	}
	f.tokens.mu.RUnlock()

	sort.Slice(owned, func(i, j int) bool {
		if !owned[i].CreatedAt().Equal(owned[j].CreatedAt()) {
			return owned[i].CreatedAt().After(owned[j].CreatedAt())
		}
		return owned[i].ID().String() < owned[j].ID().String()
	})

	total := len(owned)
	start := min(offset, total)
	end := min(start+limit, total)
	records := make([]listmytokens.TokenRecord, 0, end-start)
	for _, token := range owned[start:end] {
		scopes := make([]string, 0, len(token.Scopes()))
		for _, scope := range token.Scopes() {
			scopes = append(scopes, scope.String())
		}
		records = append(records, listmytokens.TokenRecord{
			ID:         token.ID().String(),
			Name:       token.Name(),
			Prefix:     token.TokenPrefix(),
			Scopes:     scopes,
			CreatedAt:  token.CreatedAt(),
			LastUsedAt: token.LastUsedAt(),
			ExpiresAt:  token.ExpiresAt(),
			Revoked:    token.IsRevoked(),
		})
	}
	return records, total, nil
}
