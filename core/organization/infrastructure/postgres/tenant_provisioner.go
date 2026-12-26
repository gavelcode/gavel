package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	tenantagg "github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	useragg "github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	"github.com/usegavel/gavel/core/organization/domain/services"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

type TenantProvisioner struct {
	db *database.DB
}

var _ services.TenantProvisioner = (*TenantProvisioner)(nil)

func NewTenantProvisioner(db *database.DB) *TenantProvisioner {
	return &TenantProvisioner{db: db}
}

func (p *TenantProvisioner) Provision(ctx context.Context, tenant tenantagg.Tenant, admin useragg.User) (provisionErr error) {
	transaction, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin provision tx: %w", err)
	}
	defer func() {
		if rollbackErr := transaction.Rollback(); rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
			provisionErr = errors.Join(provisionErr, fmt.Errorf("rollback provision tx: %w", rollbackErr))
		}
	}()

	if err := NewTenantRepo(transaction).Save(ctx, tenant); err != nil {
		return fmt.Errorf("save tenant: %w", err)
	}
	if err := NewUserRepo(transaction).Save(ctx, admin); err != nil {
		return fmt.Errorf("save admin: %w", err)
	}
	if err := transaction.Commit(); err != nil {
		return fmt.Errorf("commit provision tx: %w", err)
	}
	return nil
}
