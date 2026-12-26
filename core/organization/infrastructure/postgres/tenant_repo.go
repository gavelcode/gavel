package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"

	tenantagg "github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/organization/domain/repositories"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

type TenantRepo struct {
	db database.Querier
}

var _ repositories.TenantRepository = (*TenantRepo)(nil)

func NewTenantRepo(db database.Querier) *TenantRepo {
	return &TenantRepo{db: db}
}

func (r *TenantRepo) Save(ctx context.Context, tenant tenantagg.Tenant) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO iam_tenants (id, slug, display_name, status, created_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET
		    slug = EXCLUDED.slug,
		    display_name = EXCLUDED.display_name,
		    status = EXCLUDED.status
	`,
		tenant.ID().UUID(),
		tenant.Slug().String(),
		tenant.DisplayName(),
		tenant.Status().String(),
		tenant.CreatedAt(),
	)
	if err != nil {
		if database.IsUniqueViolation(err, "iam_tenants_slug_key") {
			return fmt.Errorf("%w: %s", tenantagg.ErrSlugTaken, tenant.Slug())
		}
		return fmt.Errorf("save tenant: %w", err)
	}
	return nil
}

func (r *TenantRepo) ByID(ctx context.Context, id tenantvo.TenantID) (tenantagg.Tenant, error) {
	return r.scanOne(ctx, `WHERE id = ?`, id.UUID())
}

func (r *TenantRepo) BySlug(ctx context.Context, slug tenantvo.Slug) (tenantagg.Tenant, error) {
	return r.scanOne(ctx, `WHERE slug = ?`, slug.String())
}

func (r *TenantRepo) scanOne(ctx context.Context, where string, args ...any) (tenantagg.Tenant, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id, slug, display_name, status, created_at
		FROM iam_tenants
	`+where, args...)

	var idVal uuid.UUID
	var slugRaw, displayName, statusRaw string
	var createdAt sql.NullTime
	if err := row.Scan(&idVal, &slugRaw, &displayName, &statusRaw, &createdAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return tenantagg.Tenant{}, fmt.Errorf("%w", tenantagg.ErrTenantNotFound)
		}
		return tenantagg.Tenant{}, fmt.Errorf("scan tenant: %w", err)
	}

	tenantID := tenantvo.NewTenantID(idVal)
	slug, err := tenantvo.NewSlug(slugRaw)
	if err != nil {
		return tenantagg.Tenant{}, fmt.Errorf("hydrate tenant slug: %w", err)
	}
	status, err := tenantvo.NewStatus(statusRaw)
	if err != nil {
		return tenantagg.Tenant{}, fmt.Errorf("hydrate tenant status: %w", err)
	}
	reconstituted, err := tenantagg.ReconstituteTenant(tenantID, slug, displayName, status, createdAt.Time)
	if err != nil {
		return tenantagg.Tenant{}, fmt.Errorf("reconstitute tenant: %w", err)
	}
	return reconstituted, nil
}
