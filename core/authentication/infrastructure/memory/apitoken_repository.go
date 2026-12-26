package memory

import (
	"context"
	"fmt"
	"sync"

	"github.com/usegavel/gavel/core/authentication/domain/aggregates/apitoken"
	"github.com/usegavel/gavel/core/authentication/domain/repositories"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
)

var _ repositories.APITokenRepository = (*APITokenRepository)(nil)

type APITokenRepository struct {
	mu       sync.RWMutex
	byID     map[string]apitoken.APIToken
	idByHash map[string]string
}

func NewAPITokenRepository() *APITokenRepository {
	return &APITokenRepository{
		byID:     make(map[string]apitoken.APIToken),
		idByHash: make(map[string]string),
	}
}

func (r *APITokenRepository) Save(_ context.Context, token apitoken.APIToken) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	tokenID := token.ID().String()
	hash := token.TokenHash().String()
	current, exists := r.byID[tokenID]
	if token.Version() == 0 && exists {
		return fmt.Errorf("%w: %s", apitoken.ErrConcurrentUpdate, tokenID)
	}
	if token.Version() > 0 && (!exists || current.Version() != token.Version()) {
		return fmt.Errorf("%w: %s at version %d", apitoken.ErrConcurrentUpdate, tokenID, token.Version())
	}
	next, err := apitoken.ReconstituteAPIToken(
		token.ID(), token.TenantID(), token.UserID(), token.Name(), token.TokenHash(), token.TokenPrefix(),
		token.Scopes(), token.CreatedAt(), token.ExpiresAt(), token.LastUsedAt(), token.IsRevoked(), token.Version()+1)
	if err != nil {
		return fmt.Errorf("advance api token version: %w", err)
	}
	r.byID[tokenID] = next
	r.idByHash[hash] = tokenID
	return nil
}

func (r *APITokenRepository) ByID(_ context.Context, id apitokenvo.APITokenID) (apitoken.APIToken, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	tok, ok := r.byID[id.String()]
	if !ok {
		return apitoken.APIToken{}, fmt.Errorf("%w: %s", apitoken.ErrNotFound, id.String())
	}
	return tok, nil
}

func (r *APITokenRepository) ByTokenHash(_ context.Context, hash apitokenvo.SecretHash) (apitoken.APIToken, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	id, ok := r.idByHash[hash.String()]
	if !ok {
		return apitoken.APIToken{}, fmt.Errorf("%w: %s", apitoken.ErrNotFound, hash.String())
	}
	return r.byID[id], nil
}
