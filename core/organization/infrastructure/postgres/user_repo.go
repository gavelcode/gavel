package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"

	useragg "github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	"github.com/usegavel/gavel/core/organization/domain/repositories"
	tenantagg "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

type UserRepo struct {
	db database.Querier
}

var _ repositories.UserRepository = (*UserRepo)(nil)

func NewUserRepo(db database.Querier) *UserRepo {
	return &UserRepo{db: db}
}

func (r *UserRepo) Save(ctx context.Context, user useragg.User) error {
	var result sql.Result
	var err error
	if user.Version() == 0 {
		result, err = r.db.ExecContext(ctx, `
			INSERT INTO iam_users (id, tenant_id, email, display_name, role, is_active, created_at, version)
			VALUES (?, ?, ?, ?, ?, ?, ?, 1)
			ON CONFLICT (id) DO NOTHING
		`,
			user.ID().UUID(), user.TenantID().UUID(), user.Email().String(),
			user.DisplayName(), user.Role().String(), user.IsActive(), user.CreatedAt(),
		)
	} else {
		result, err = r.db.ExecContext(ctx, `
			UPDATE iam_users
			SET email = ?, display_name = ?, role = ?, is_active = ?, version = version + 1
			WHERE id = ? AND version = ?
		`,
			user.Email().String(), user.DisplayName(), user.Role().String(), user.IsActive(),
			user.ID().UUID(), user.Version(),
		)
	}
	if err != nil {
		if database.IsUniqueViolation(err, "iam_users_tenant_id_email_key") {
			return fmt.Errorf("%w: %s", useragg.ErrEmailAlreadyInUse, user.Email())
		}
		return fmt.Errorf("save user: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("save user: %w", err)
	}
	if affected == 0 {
		return fmt.Errorf("%w: %s at version %d", useragg.ErrConcurrentUpdate, user.ID(), user.Version())
	}
	return nil
}

func (r *UserRepo) ByID(ctx context.Context, id uservo.UserID) (useragg.User, error) {
	return r.scanOne(ctx, `WHERE id = ?`, id.UUID())
}

func (r *UserRepo) ByEmail(ctx context.Context, tenantID tenantagg.TenantID, email uservo.Email) (useragg.User, error) {
	return r.scanOne(ctx, `WHERE tenant_id = ? AND email = ?`, tenantID.UUID(), email.String())
}

func (r *UserRepo) CountByTenant(ctx context.Context, tenantID tenantagg.TenantID) (int, error) {
	row := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM iam_users WHERE tenant_id = ?`, tenantID.UUID())
	var n int
	if err := row.Scan(&n); err != nil {
		return 0, fmt.Errorf("count users: %w", err)
	}
	return n, nil
}

func (r *UserRepo) scanOne(ctx context.Context, where string, args ...any) (useragg.User, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id, tenant_id, email, display_name, role, is_active, created_at, version
		FROM iam_users
	`+where, args...)

	var idVal, tenantIDVal uuid.UUID
	var emailRaw, displayName, roleRaw string
	var isActive bool
	var createdAt sql.NullTime
	var version int
	if err := row.Scan(&idVal, &tenantIDVal, &emailRaw, &displayName, &roleRaw, &isActive, &createdAt, &version); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return useragg.User{}, fmt.Errorf("%w", useragg.ErrUserNotFound)
		}
		return useragg.User{}, fmt.Errorf("scan user: %w", err)
	}

	userID := uservo.NewUserID(idVal)
	tenantID := tenantagg.NewTenantID(tenantIDVal)
	email, err := uservo.NewEmail(emailRaw)
	if err != nil {
		return useragg.User{}, fmt.Errorf("hydrate email: %w", err)
	}
	role, err := uservo.NewRole(roleRaw)
	if err != nil {
		return useragg.User{}, fmt.Errorf("hydrate role: %w", err)
	}

	reconstituted, err := useragg.ReconstituteUser(userID, tenantID, email, displayName, role, isActive, createdAt.Time, version)
	if err != nil {
		return useragg.User{}, fmt.Errorf("reconstitute user: %w", err)
	}
	return reconstituted, nil
}
