package memory

import (
	"context"
	"fmt"
	"sync"

	tenantagg "github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/organization/domain/repositories"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

var _ repositories.TenantRepository = (*TenantRepository)(nil)

type TenantRepository struct {
	mu     sync.RWMutex
	byID   map[string]tenantagg.Tenant
	bySlug map[string]string
}

func NewTenantRepository() *TenantRepository {
	return &TenantRepository{
		byID:   make(map[string]tenantagg.Tenant),
		bySlug: make(map[string]string),
	}
}

func (r *TenantRepository) Save(_ context.Context, tenant tenantagg.Tenant) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	slug := tenant.Slug().String()
	if existingID, taken := r.bySlug[slug]; taken && existingID != tenant.ID().String() {
		return fmt.Errorf("%w: %s", tenantagg.ErrSlugTaken, slug)
	}
	r.byID[tenant.ID().String()] = tenant
	r.bySlug[slug] = tenant.ID().String()
	return nil
}

func (r *TenantRepository) remove(tenantID tenantvo.TenantID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	stored, ok := r.byID[tenantID.String()]
	if !ok {
		return
	}
	delete(r.bySlug, stored.Slug().String())
	delete(r.byID, tenantID.String())
}

func (r *TenantRepository) ByID(_ context.Context, id tenantvo.TenantID) (tenantagg.Tenant, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	tenant, ok := r.byID[id.String()]
	if !ok {
		return tenantagg.Tenant{}, fmt.Errorf("%w: %s", tenantagg.ErrTenantNotFound, id.String())
	}
	return tenant, nil
}

func (r *TenantRepository) BySlug(_ context.Context, slug tenantvo.Slug) (tenantagg.Tenant, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	id, ok := r.bySlug[slug.String()]
	if !ok {
		return tenantagg.Tenant{}, fmt.Errorf("%w: %s", tenantagg.ErrTenantNotFound, slug.String())
	}
	return r.byID[id], nil
}
