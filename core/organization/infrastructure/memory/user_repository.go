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
	return r.save(user)
}

func (r *UserRepository) save(user useragg.User) error {
	key := tenantEmailKey(user.TenantID(), user.Email())
	current, exists := r.byID[user.ID().String()]
	if user.Version() == 0 && exists {
		return fmt.Errorf("%w: %s", useragg.ErrConcurrentUpdate, user.ID())
	}
	if user.Version() > 0 && (!exists || current.Version() != user.Version()) {
		return fmt.Errorf("%w: %s at version %d", useragg.ErrConcurrentUpdate, user.ID(), user.Version())
	}
	if existingID, taken := r.idByTenantEmail[key]; taken && existingID != user.ID().String() {
		return fmt.Errorf("%w: %s", useragg.ErrEmailAlreadyInUse, user.Email().String())
	}
	next, err := useragg.ReconstituteUser(
		user.ID(), user.TenantID(), user.Email(), user.DisplayName(), user.Role(), user.IsActive(), user.IsPending(), user.CreatedAt(), user.ActiveSince(), user.Version()+1)
	if err != nil {
		return fmt.Errorf("advance user version: %w", err)
	}
	if exists {
		delete(r.idByTenantEmail, tenantEmailKey(current.TenantID(), current.Email()))
	}
	r.byID[user.ID().String()] = next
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

func (r *UserRepository) ChangeMember(
	_ context.Context, tenantID tenantagg.TenantID, userID uservo.UserID,
	change func(member *useragg.User, others uservo.OtherAdministrators) error,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	member, ok := r.byID[userID.String()]
	if !ok || !member.TenantID().Equal(tenantID) {
		return fmt.Errorf("%w: %s", useragg.ErrUserNotFound, userID.String())
	}
	remaining := 0
	for _, other := range r.byID {
		if other.TenantID().Equal(tenantID) && other.IsActive() && other.Role().IsAdmin() && !other.ID().Equal(member.ID()) {
			remaining++
		}
	}
	others, err := uservo.NewOtherAdministrators(remaining)
	if err != nil {
		return fmt.Errorf("count the other administrators: %w", err)
	}
	if err := change(&member, others); err != nil {
		return fmt.Errorf("change member %s: %w", userID.String(), err)
	}
	if len(member.Events()) == 0 {
		return nil
	}
	return r.save(member)
}
