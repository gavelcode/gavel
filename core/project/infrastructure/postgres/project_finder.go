package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	projectgetbykey "github.com/usegavel/gavel/core/project/application/getbykey"
	projectlist "github.com/usegavel/gavel/core/project/application/list"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
)

type ProjectFinder struct {
	db *database.DB
}

func NewProjectFinder(db *database.DB) *ProjectFinder {
	return &ProjectFinder{db: db}
}

func (q *ProjectFinder) List(ctx context.Context, tenantID tenant.TenantID, limit, offset int) ([]projectlist.ProjectSummary, int, error) {
	var items []projectlist.ProjectSummary
	var total int
	err := database.ReadInOneView(ctx, q.db, "the project list", func(transaction *database.Tx) error {
		var err error
		items, total, err = listIn(ctx, transaction, tenantID, limit, offset)
		return err
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list the projects: %w", err)
	}
	return items, total, nil
}

func listIn(ctx context.Context, transaction *database.Tx, tenantID tenant.TenantID, limit, offset int) (items []projectlist.ProjectSummary, total int, err error) {
	if err := transaction.QueryRowContext(ctx, "SELECT COUNT(*) FROM projects WHERE tenant_id = ?", tenantID.UUID()).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count projects: %w", err)
	}

	rows, err := transaction.QueryContext(ctx, `
		SELECT p.id, p.key, p.name, p.default_branch, p.created_at
		FROM projects p
		WHERE p.tenant_id = ?
		ORDER BY p.created_at DESC, p.id
		LIMIT ? OFFSET ?
	`, tenantID.UUID(), limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("query the projects: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			items, total, err = nil, 0, fmt.Errorf("close the projects: %w", closeErr)
		}
	}()

	for rows.Next() {
		var summary projectlist.ProjectSummary
		var createdAtStr string
		if err := rows.Scan(&summary.ID, &summary.Key, &summary.Name, &summary.DefaultBranch, &createdAtStr); err != nil {
			return nil, 0, fmt.Errorf("scan a project: %w", err)
		}
		summary.CreatedAt, err = database.ParseTime(createdAtStr)
		if err != nil {
			return nil, 0, database.Unreadable("project "+summary.ID, fmt.Errorf("created_at: %w", err))
		}
		items = append(items, summary)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("read the projects: %w", err)
	}
	return items, total, nil
}

func (q *ProjectFinder) GetByKey(ctx context.Context, tenantID tenant.TenantID, key string) (*projectgetbykey.ProjectDetail, error) {
	raw, err := q.getProject(ctx, "SELECT p.id, p.key, p.name, p.target_pattern, p.default_branch, p.created_at, p.quality_gate_decided FROM projects p WHERE p.key = ? AND p.tenant_id = ?", tenantID, key)
	if err != nil {
		return nil, err
	}
	return &projectgetbykey.ProjectDetail{
		ID:                 raw.id,
		Key:                raw.key,
		Name:               raw.name,
		TargetPattern:      raw.targetPattern,
		DefaultBranch:      raw.defaultBranch,
		CreatedAt:          raw.createdAt,
		Languages:          raw.languages,
		QualityGateRules:   toQualityGateRules(raw.qgRules),
		QualityGateDecided: raw.gateDecided,
	}, nil
}

func (q *ProjectFinder) getProject(ctx context.Context, query string, tenantID tenant.TenantID, param string) (*projectDetailRow, error) {
	var detail *projectDetailRow
	err := database.ReadInOneView(ctx, q.db, "project "+param, func(transaction *database.Tx) error {
		var err error
		detail, err = projectDetailIn(ctx, transaction, query, tenantID, param)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("read the project: %w", err)
	}
	return detail, nil
}

func projectDetailIn(ctx context.Context, transaction *database.Tx, query string, tenantID tenant.TenantID, param string) (*projectDetailRow, error) {
	var detail projectDetailRow
	var createdAtStr string
	err := transaction.QueryRowContext(ctx, query, param, tenantID.UUID()).Scan(
		&detail.id, &detail.key, &detail.name, &detail.targetPattern, &detail.defaultBranch, &createdAtStr, &detail.gateDecided)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("%w: %s", projectagg.ErrProjectNotFound, param)
		}
		return nil, fmt.Errorf("query project %s: %w", param, err)
	}
	detail.createdAt, err = database.ParseTime(createdAtStr)
	if err != nil {
		return nil, database.Unreadable("project "+detail.id, fmt.Errorf("created_at: %w", err))
	}

	languages, err := loadLanguageStrings(ctx, transaction, detail.id)
	if err != nil {
		return nil, fmt.Errorf("load languages of project %s: %w", detail.id, err)
	}
	detail.languages = languages

	projectUUID, err := uuid.Parse(detail.id)
	if err != nil {
		return nil, database.Unreadable("project "+detail.id, fmt.Errorf("id: %w", err))
	}
	policy, err := reading{transaction: transaction}.loadGatePolicy(ctx, projectUUID)
	if err != nil {
		return nil, fmt.Errorf("load quality gate of project %s: %w", detail.id, err)
	}
	detail.qgRules = policy.Rules()
	detail.gateDecided = policy.GateDecided(detail.gateDecided)

	return &detail, nil
}

func loadLanguageStrings(ctx context.Context, transaction *database.Tx, projectID string) (langs []string, err error) {
	rows, err := transaction.QueryContext(ctx,
		"SELECT language FROM project_languages WHERE project_id = ?", projectID)
	if err != nil {
		return nil, fmt.Errorf("query the languages: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			langs, err = nil, fmt.Errorf("close the languages: %w", closeErr)
		}
	}()

	langs = make([]string, 0)
	for rows.Next() {
		var l string
		if err := rows.Scan(&l); err != nil {
			return nil, fmt.Errorf("scan a language: %w", err)
		}
		langs = append(langs, l)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read the languages: %w", err)
	}
	return langs, nil
}

func toQualityGateRules(rules []gatepolicy.Rule) []projectgetbykey.QualityGateRuleView {
	views := make([]projectgetbykey.QualityGateRuleView, len(rules))
	for i, rule := range rules {
		views[i] = projectgetbykey.QualityGateRuleView{
			Subtype:      rule.Subtype(),
			StrategyType: rule.Strategy(),
			Thresholds:   rule.Thresholds(),
			Forbidden:    rule.Forbidden(),
			MinResolved:  rule.MinResolved(),
			MinDelta:     rule.MinDelta(),
		}
	}
	return views
}
