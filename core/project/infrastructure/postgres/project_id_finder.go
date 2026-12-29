package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/getid"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
)

var _ getid.Finder = (*ProjectFinder)(nil)

func (q *ProjectFinder) IDOf(ctx context.Context, tenantID tenant.TenantID, key string) (string, error) {
	var projectID string
	err := q.db.QueryRowContext(ctx, "SELECT id FROM projects WHERE tenant_id = ? AND key = ?", tenantID.UUID(), key).Scan(&projectID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("%w: %s", projectagg.ErrProjectNotFound, key)
	}
	if err != nil {
		return "", fmt.Errorf("query project id: %w", err)
	}
	return projectID, nil
}
