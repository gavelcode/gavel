package postgres

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/google/uuid"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/project/domain/aggregates"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/language"
	"github.com/usegavel/gavel/core/shared/domain/failure"
)

var errProjectNotFound = failure.New("project not found", failure.NotFound)

type Repository struct {
	db *database.DB
}

func NewRepository(db *database.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Save(ctx context.Context, project aggregates.Project) error {
	transaction, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = transaction.Rollback() }()

	_, err = transaction.ExecContext(ctx, `
		INSERT INTO projects (id, key, name, target_pattern, default_branch, tenant_id)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
		    name = excluded.name,
		    target_pattern = excluded.target_pattern,
		    default_branch = excluded.default_branch,
		    updated_at = ?
	`, project.ID().UUID(), project.Key(), project.Name(),
		project.TargetPattern(), project.DefaultBranch(), project.TenantID().UUID(), database.Now())
	if err != nil {
		return fmt.Errorf("upsert project: %w", err)
	}

	if err := r.replaceLanguages(ctx, transaction, project); err != nil {
		return fmt.Errorf("replace languages: %w", err)
	}

	if err := r.replaceQualityGateRules(ctx, transaction, project); err != nil {
		return fmt.Errorf("replace quality gate rules: %w", err)
	}

	return transaction.Commit()
}

func (r *Repository) replaceLanguages(ctx context.Context, transaction *database.Tx, project aggregates.Project) error {
	_, err := transaction.ExecContext(ctx, "DELETE FROM project_languages WHERE project_id = ?", project.ID().UUID())
	if err != nil {
		return err
	}

	for _, lang := range project.Languages() {
		_, err = transaction.ExecContext(ctx, `
			INSERT INTO project_languages (project_id, language) VALUES (?, ?)
		`, project.ID().UUID(), lang.String())
		if err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) replaceQualityGateRules(ctx context.Context, transaction *database.Tx, project aggregates.Project) error {
	_, err := transaction.ExecContext(ctx, "DELETE FROM project_quality_gate_rules WHERE project_id = ?", project.ID().UUID())
	if err != nil {
		return err
	}

	for sortOrder, rule := range project.GatePolicy().Rules() {
		strategyType, strategyParams, err := serializeRule(rule)
		if err != nil {
			return err
		}
		_, err = transaction.ExecContext(ctx, `
			INSERT INTO project_quality_gate_rules
			    (project_id, subtype, strategy_type, strategy_params, sort_order)
			VALUES (?, ?, ?, ?, ?)
		`, project.ID().UUID(), rule.Subtype(),
			strategyType, strategyParams, sortOrder)
		if err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) FindByID(ctx context.Context, tenantID tenant.TenantID, id valueobjects.ProjectID) (aggregates.Project, error) {
	return r.findProject(ctx, "SELECT id, key, name, target_pattern, default_branch FROM projects WHERE id = ? AND tenant_id = ?", tenantID, id.UUID(), id.String())
}

func (r *Repository) FindByName(ctx context.Context, tenantID tenant.TenantID, name string) (aggregates.Project, error) {
	return r.findProject(ctx, "SELECT id, key, name, target_pattern, default_branch FROM projects WHERE name = ? AND tenant_id = ?", tenantID, name, name)
}

func (r *Repository) FindByKey(ctx context.Context, tenantID tenant.TenantID, key string) (aggregates.Project, error) {
	return r.findProject(ctx, "SELECT id, key, name, target_pattern, default_branch FROM projects WHERE key = ? AND tenant_id = ?", tenantID, key, key)
}

func (r *Repository) findProject(ctx context.Context, query string, tenantID tenant.TenantID, param any, label string) (aggregates.Project, error) {
	var idVal uuid.UUID
	var key, name, targetPattern, branch string
	err := r.db.QueryRowContext(ctx, query, param, tenantID.UUID()).Scan(&idVal, &key, &name, &targetPattern, &branch)
	if err != nil {
		if err == sql.ErrNoRows {
			return aggregates.Project{}, fmt.Errorf("%w: %s", errProjectNotFound, label)
		}
		return aggregates.Project{}, fmt.Errorf("query project: %w", err)
	}

	projectID := valueobjects.NewProjectID(idVal)

	languages, err := r.loadLanguages(ctx, idVal)
	if err != nil {
		return aggregates.Project{}, fmt.Errorf("load languages: %w", err)
	}

	gatePolicy, err := r.loadGatePolicy(ctx, idVal)
	if err != nil {
		return aggregates.Project{}, fmt.Errorf("load quality gate: %w", err)
	}

	project, err := aggregates.ReconstituteProject(projectID, tenantID, key, name, targetPattern, branch, languages, gatePolicy, nil)
	if err != nil {
		return aggregates.Project{}, fmt.Errorf("reconstitute project: %w", err)
	}
	return project, nil
}

func (r *Repository) loadLanguages(ctx context.Context, projectID uuid.UUID) ([]language.Language, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT language FROM project_languages WHERE project_id = ?
	`, projectID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var languages []language.Language
	for rows.Next() {
		var langStr string
		if err := rows.Scan(&langStr); err != nil {
			return nil, err
		}
		lang, err := language.NewLanguage(langStr)
		if err != nil {
			return nil, err
		}
		languages = append(languages, lang)
	}
	return languages, rows.Err()
}

func (r *Repository) loadGatePolicy(ctx context.Context, projectID uuid.UUID) (gatepolicy.Policy, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT subtype, strategy_type, strategy_params
		FROM project_quality_gate_rules
		WHERE project_id = ? ORDER BY sort_order
	`, projectID)
	if err != nil {
		return gatepolicy.Policy{}, err
	}
	defer func() { _ = rows.Close() }()

	var rules []gatepolicy.Rule
	for rows.Next() {
		var subtype, strategyType, strategyParams string
		if err := rows.Scan(&subtype, &strategyType, &strategyParams); err != nil {
			return gatepolicy.Policy{}, err
		}
		rule, err := deserializeRule(subtype, strategyType, strategyParams)
		if err != nil {
			return gatepolicy.Policy{}, fmt.Errorf("deserialize strategy %q: %w", strategyType, err)
		}
		rules = append(rules, rule)
	}
	if err := rows.Err(); err != nil {
		return gatepolicy.Policy{}, err
	}

	policy, err := gatepolicy.NewPolicy(rules)
	if err != nil {
		return gatepolicy.Policy{}, fmt.Errorf("build gate policy: %w", err)
	}
	return policy, nil
}
