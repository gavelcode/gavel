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
			INSERT INTO iam_users (id, tenant_id, email, display_name, role, is_active, pending, created_at, active_since, version)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 1)
			ON CONFLICT (id) DO NOTHING
		`,
			user.ID().UUID(), user.TenantID().UUID(), user.Email().String(),
			user.DisplayName(), user.Role().String(), user.IsActive(), user.IsPending(), user.CreatedAt(), user.ActiveSince(),
		)
	} else {
		result, err = r.db.ExecContext(ctx, `
			UPDATE iam_users
			SET email = ?, display_name = ?, role = ?, is_active = ?, pending = ?, active_since = ?, version = version + 1
			WHERE id = ? AND version = ?
		`,
			user.Email().String(), user.DisplayName(), user.Role().String(), user.IsActive(), user.IsPending(), user.ActiveSince(),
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
		SELECT id, tenant_id, email, display_name, role, is_active, pending, created_at, active_since, version
		FROM iam_users
	`+where, args...)

	var idVal, tenantIDVal uuid.UUID
	var emailRaw, displayName, roleRaw string
	var isActive, pending bool
	var createdAt, activeSince sql.NullTime
	var version int
	if err := row.Scan(&idVal, &tenantIDVal, &emailRaw, &displayName, &roleRaw, &isActive, &pending, &createdAt, &activeSince, &version); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return useragg.User{}, fmt.Errorf("%w", useragg.ErrUserNotFound)
		}
		return useragg.User{}, fmt.Errorf("scan user: %w", err)
	}

	userID := uservo.NewUserID(idVal)
	tenantID := tenantagg.NewTenantID(tenantIDVal)
	email, err := uservo.ReconstituteEmail(emailRaw)
	if err != nil {
		return useragg.User{}, database.Unreadable("user "+userID.String(), fmt.Errorf("email: %w", err))
	}
	role, err := uservo.NewRole(roleRaw)
	if err != nil {
		return useragg.User{}, database.Unreadable("user "+userID.String(), fmt.Errorf("role: %w", err))
	}

	reconstituted, err := useragg.ReconstituteUser(userID, tenantID, email, displayName, role, isActive, pending, createdAt.Time, activeSince.Time, version)
	if err != nil {
		return useragg.User{}, database.Unreadable("user "+userID.String(), fmt.Errorf("reconstitute: %w", err))
	}
	return reconstituted, nil
}

type transactionStarter interface {
	BeginTx(ctx context.Context, opts *sql.TxOptions) (*database.Tx, error)
}

func (r *UserRepo) ChangeMember(
	ctx context.Context, tenantID tenantagg.TenantID, userID uservo.UserID,
	change func(member *useragg.User, others uservo.OtherAdministrators) error,
) (changeErr error) {
	starter, ok := r.db.(transactionStarter)
	if !ok {
		return errors.New("change member: the repository was built over a transaction, and a change opens its own")
	}
	transaction, err := starter.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin the change of a member: %w", err)
	}
	defer func() {
		if rollbackErr := transaction.Rollback(); rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
			changeErr = errors.Join(changeErr, fmt.Errorf("roll back the change of a member: %w", rollbackErr))
		}
	}()

	var locked uuid.UUID
	if err := transaction.QueryRowContext(ctx, `SELECT id FROM iam_tenants WHERE id = ? FOR UPDATE`, tenantID.UUID()).Scan(&locked); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: %s", useragg.ErrUserNotFound, userID)
		}
		return fmt.Errorf("lock the organization of a member: %w", err)
	}
	members := &UserRepo{db: transaction}
	member, err := members.ByID(ctx, userID)
	if err != nil {
		return fmt.Errorf("find the member to change: %w", err)
	}
	if !member.TenantID().Equal(tenantID) {
		return fmt.Errorf("%w: %s", useragg.ErrUserNotFound, userID)
	}
	var remaining int
	if err := transaction.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM iam_users
		WHERE tenant_id = ? AND role = ? AND is_active AND id <> ?
	`, tenantID.UUID(), uservo.RoleAdmin.String(), userID.UUID()).Scan(&remaining); err != nil {
		return fmt.Errorf("count the other administrators: %w", err)
	}
	others, err := uservo.NewOtherAdministrators(remaining)
	if err != nil {
		return fmt.Errorf("count the other administrators: %w", err)
	}
	if err := change(&member, others); err != nil {
		return fmt.Errorf("change member %s: %w", userID, err)
	}
	if len(member.Events()) == 0 {
		return nil
	}
	if err := members.Save(ctx, member); err != nil {
		return fmt.Errorf("save the changed member: %w", err)
	}
	if err := transaction.Commit(); err != nil {
		return fmt.Errorf("commit the change of a member: %w", err)
	}
	return nil
}
