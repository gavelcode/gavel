package memory

import (
	"context"
	"fmt"
	"sync"

	useragg "github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	"github.com/usegavel/gavel/core/organization/domain/repositories"
	tenantagg "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

var _ repositories.UserRepository = (*UserRepository)(nil)

type UserRepository struct {
	mu              sync.RWMutex
	byID            map[string]useragg.User
	idByTenantEmail map[string]string
}

func NewUserRepository() *UserRepository {
	return &UserRepository{
		byID:            make(map[string]useragg.User),
		idByTenantEmail: make(map[string]string),
	}
}

func tenantEmailKey(tenantID tenantagg.TenantID, email uservo.Email) string {
	return tenantID.String() + "|" + email.String()
}

func (r *UserRepository) Save(_ context.Context, user useragg.User) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := tenantEmailKey(user.TenantID(), user.Email())
	if existingID, taken := r.idByTenantEmail[key]; taken && existingID != user.ID().String() {
		return fmt.Errorf("%w: %s", useragg.ErrEmailAlreadyInUse, user.Email().String())
	}
	r.byID[user.ID().String()] = user
	r.idByTenantEmail[key] = user.ID().String()
	return nil
}

func (r *UserRepository) ByID(_ context.Context, id uservo.UserID) (useragg.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	user, ok := r.byID[id.String()]
	if !ok {
		return useragg.User{}, fmt.Errorf("%w: %s", useragg.ErrUserNotFound, id.String())
	}
	return user, nil
}

func (r *UserRepository) ByEmail(_ context.Context, tenantID tenantagg.TenantID, email uservo.Email) (useragg.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	id, ok := r.idByTenantEmail[tenantEmailKey(tenantID, email)]
	if !ok {
		return useragg.User{}, fmt.Errorf("%w: %s/%s", useragg.ErrUserNotFound, tenantID.String(), email.String())
	}
	return r.byID[id], nil
}

func (r *UserRepository) CountByTenant(_ context.Context, tenantID tenantagg.TenantID) (int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	count := 0
	for _, user := range r.byID {
		if user.TenantID().Equal(tenantID) {
			count++
		}
	}
	return count, nil
}
