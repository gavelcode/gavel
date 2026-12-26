package memory

import (
	"context"
	"fmt"
	"sync"

	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/repositories"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

var _ repositories.PasswordCredentialRepository = (*PasswordCredentialRepository)(nil)

type PasswordCredentialRepository struct {
	mu     sync.RWMutex
	byUser map[string]passwordcredential.PasswordCredential
}

func NewPasswordCredentialRepository() *PasswordCredentialRepository {
	return &PasswordCredentialRepository{byUser: make(map[string]passwordcredential.PasswordCredential)}
}

func (r *PasswordCredentialRepository) Save(_ context.Context, credential passwordcredential.PasswordCredential) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := credential.UserID().String()
	current, exists := r.byUser[key]
	if credential.Version() == 0 && exists {
		return fmt.Errorf("%w: %s", passwordcredential.ErrConcurrentUpdate, credential.UserID())
	}
	if credential.Version() > 0 && (!exists || current.Version() != credential.Version()) {
		return fmt.Errorf("%w: %s at version %d", passwordcredential.ErrConcurrentUpdate, credential.UserID(), credential.Version())
	}
	next, err := passwordcredential.ReconstitutePasswordCredential(
		credential.UserID(), credential.Hash(), credential.MustChange(), credential.ChangedAt(),
		credential.FailedAttempts(), credential.LastFailureAt(), credential.Version()+1)
	if err != nil {
		return fmt.Errorf("advance password credential version: %w", err)
	}
	r.byUser[key] = next
	return nil
}

func (r *PasswordCredentialRepository) ByUserID(_ context.Context, userID uservo.UserID) (passwordcredential.PasswordCredential, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	credential, ok := r.byUser[userID.String()]
	if !ok {
		return passwordcredential.PasswordCredential{}, fmt.Errorf("%w: %s", passwordcredential.ErrNotFound, userID)
	}
	return credential, nil
}
