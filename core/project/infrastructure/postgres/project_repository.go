package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/language"
)

type Repository struct {
	db *database.DB
}

func NewRepository(db *database.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Save(ctx context.Context, project projectagg.Project) (err error) {
	transaction, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() {
		if rollbackErr := transaction.Rollback(); rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
			err = errors.Join(err, fmt.Errorf("roll back the save of project %s: %w", project.ID(), rollbackErr))
		}
	}()

	if err := r.writeProject(ctx, transaction, project); err != nil {
		return err
	}

	if err := r.replaceLanguages(ctx, transaction, project); err != nil {
		return fmt.Errorf("replace languages: %w", err)
	}

	if err := r.replaceQualityGateRules(ctx, transaction, project); err != nil {
		return fmt.Errorf("replace quality gate rules: %w", err)
	}

	if err := transaction.Commit(); err != nil {
		return fmt.Errorf("commit the save of project %s: %w", project.ID(), err)
	}
	return nil
}

func (r *Repository) writeProject(ctx context.Context, transaction *database.Tx, project projectagg.Project) error {
	var result sql.Result
	former, err := formerBranchesColumn(project)
	if err != nil {
		return err
	}
	if project.Version() == 0 {
		result, err = transaction.ExecContext(ctx, `
			INSERT INTO projects (id, key, name, target_pattern, default_branch, former_default_branches, quality_gate_decided, tenant_id, version)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, 1)
			ON CONFLICT (id) DO NOTHING
		`, project.ID().UUID(), project.Key().String(), project.Name().String(),
			project.Pattern().String(), project.DefaultBranch().String(), former, project.GateDecided(), project.TenantID().UUID())
	} else {
		result, err = transaction.ExecContext(ctx, `
			UPDATE projects
			SET name = ?, target_pattern = ?, default_branch = ?, former_default_branches = ?, quality_gate_decided = ?, updated_at = ?, version = version + 1
			WHERE id = ? AND tenant_id = ? AND version = ?
		`, project.Name().String(), project.Pattern().String(), project.DefaultBranch().String(), former, project.GateDecided(), database.Now(),
			project.ID().UUID(), project.TenantID().UUID(), project.Version())
	}
	if err != nil {
		if database.IsUniqueViolation(err, "projects_tenant_key_key") {
			return fmt.Errorf("%w: %s", projectagg.ErrDuplicateProjectKey, project.Key())
		}
		return fmt.Errorf("upsert project: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("upsert project: %w", err)
	}
	if affected == 0 {
		return fmt.Errorf("%w: %s at version %d", projectagg.ErrConcurrentUpdate, project.ID(), project.Version())
	}
	return nil
}

func (r *Repository) replaceLanguages(ctx context.Context, transaction *database.Tx, project projectagg.Project) error {
	_, err := transaction.ExecContext(ctx, "DELETE FROM project_languages WHERE project_id = ?", project.ID().UUID())
	if err != nil {
		return fmt.Errorf("delete the languages of project %s: %w", project.ID(), err)
	}

	for _, lang := range project.Languages() {
		_, err = transaction.ExecContext(ctx, `
			INSERT INTO project_languages (project_id, language) VALUES (?, ?)
		`, project.ID().UUID(), lang.String())
		if err != nil {
			return fmt.Errorf("insert language %s of project %s: %w", lang, project.ID(), err)
		}
	}
	return nil
}

func (r *Repository) replaceQualityGateRules(ctx context.Context, transaction *database.Tx, project projectagg.Project) error {
	_, err := transaction.ExecContext(ctx, "DELETE FROM project_quality_gate_rules WHERE project_id = ?", project.ID().UUID())
	if err != nil {
		return fmt.Errorf("delete the quality gate rules of project %s: %w", project.ID(), err)
	}

	for sortOrder, rule := range project.GatePolicy().Rules() {
		strategyType, strategyParams, err := serializeRule(rule)
		if err != nil {
			return fmt.Errorf("serialize the %s rule of project %s: %w", rule.Subtype(), project.ID(), err)
		}
		_, err = transaction.ExecContext(ctx, `
			INSERT INTO project_quality_gate_rules
			    (project_id, subtype, strategy_type, strategy_params, sort_order, min_resolved, min_delta)
			VALUES (?, ?, ?, ?, ?, ?, ?)
		`, project.ID().UUID(), rule.Subtype(),
			strategyType, strategyParams, sortOrder, rule.MinResolved(), rule.MinDelta())
		if err != nil {
			return fmt.Errorf("insert the %s rule of project %s: %w", rule.Subtype(), project.ID(), err)
		}
	}
	return nil
}

func (r *Repository) FindByID(ctx context.Context, tenantID tenant.TenantID, projectID valueobjects.ProjectID) (projectagg.Project, error) {
	var found projectagg.Project
	err := database.ReadInOneView(ctx, r.db, "project "+projectID.String(), func(transaction *database.Tx) error {
		var err error
		found, err = reading{transaction: transaction}.project(ctx, tenantID, projectID)
		return err
	})
	if err != nil {
		return projectagg.Project{}, fmt.Errorf("read the project: %w", err)
	}
	return found, nil
}

func (r *Repository) FindByKey(ctx context.Context, tenantID tenant.TenantID, key valueobjects.Key) (projectagg.Project, error) {
	var found projectagg.Project
	err := database.ReadInOneView(ctx, r.db, "project "+key.String(), func(transaction *database.Tx) error {
		var projectID uuid.UUID
		err := transaction.QueryRowContext(ctx,
			"SELECT id FROM projects WHERE key = ? AND tenant_id = ?", key.String(), tenantID.UUID()).Scan(&projectID)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: %s", projectagg.ErrProjectNotFound, key.String())
		}
		if err != nil {
			return fmt.Errorf("query the id of project %s: %w", key.String(), err)
		}
		found, err = reading{transaction: transaction}.project(ctx, tenantID, valueobjects.NewProjectID(projectID))
		return err
	})
	if err != nil {
		return projectagg.Project{}, fmt.Errorf("read the project: %w", err)
	}
	return found, nil
}

type reading struct {
	transaction *database.Tx
}

func (r reading) project(ctx context.Context, tenantID tenant.TenantID, projectID valueobjects.ProjectID) (projectagg.Project, error) {
	var idVal uuid.UUID
	var key, name, targetPattern, branch string
	var formerColumn string
	var version int
	var gateDecided bool
	err := r.transaction.QueryRowContext(ctx,
		"SELECT id, key, name, target_pattern, default_branch, former_default_branches, quality_gate_decided, version FROM projects WHERE id = ? AND tenant_id = ?",
		projectID.UUID(), tenantID.UUID()).Scan(&idVal, &key, &name, &targetPattern, &branch, &formerColumn, &gateDecided, &version)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return projectagg.Project{}, fmt.Errorf("%w: %s", projectagg.ErrProjectNotFound, projectID.String())
		}
		return projectagg.Project{}, fmt.Errorf("query project: %w", err)
	}

	languages, err := r.loadLanguages(ctx, idVal)
	if err != nil {
		return projectagg.Project{}, fmt.Errorf("load languages of project %s: %w", projectID.String(), err)
	}

	gatePolicy, err := r.loadGatePolicy(ctx, idVal)
	if err != nil {
		return projectagg.Project{}, fmt.Errorf("load quality gate of project %s: %w", projectID.String(), err)
	}

	pattern, err := valueobjects.NewTargetPattern(targetPattern)
	if err != nil {
		return projectagg.Project{}, database.Unreadable("project "+projectID.String(), fmt.Errorf("target pattern: %w", err))
	}
	keyValue, err := valueobjects.NewKey(key)
	if err != nil {
		return projectagg.Project{}, database.Unreadable("project "+projectID.String(), fmt.Errorf("key: %w", err))
	}
	nameValue, err := valueobjects.ReconstituteName(name)
	if err != nil {
		return projectagg.Project{}, database.Unreadable("project "+projectID.String(), fmt.Errorf("name: %w", err))
	}
	branchValue, err := valueobjects.NewBranch(branch)
	if err != nil {
		return projectagg.Project{}, database.Unreadable("project "+projectID.String(), fmt.Errorf("default branch: %w", err))
	}
	former, err := formerBranchesFrom(formerColumn)
	if err != nil {
		return projectagg.Project{}, database.Unreadable("project "+projectID.String(), fmt.Errorf("former default branches: %w", err))
	}
	project, err := projectagg.ReconstituteProject(valueobjects.NewProjectID(idVal), tenantID, keyValue, nameValue, branchValue, pattern, languages, gatePolicy, gateDecided, former, version)
	if err != nil {
		return projectagg.Project{}, database.Unreadable("project "+projectID.String(), fmt.Errorf("reconstitute: %w", err))
	}
	return project, nil
}

func (r reading) loadLanguages(ctx context.Context, projectID uuid.UUID) (languages []language.Language, err error) {
	rows, err := r.transaction.QueryContext(ctx, `
		SELECT language FROM project_languages WHERE project_id = ?
	`, projectID)
	if err != nil {
		return nil, fmt.Errorf("query the languages: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			languages, err = nil, fmt.Errorf("close the languages: %w", closeErr)
		}
	}()

	for rows.Next() {
		var langStr string
		if err := rows.Scan(&langStr); err != nil {
			return nil, fmt.Errorf("scan a language: %w", err)
		}
		lang, err := language.NewLanguage(langStr)
		if err != nil {
			return nil, database.Unreadable("project "+projectID.String(), fmt.Errorf("language %q: %w", langStr, err))
		}
		languages = append(languages, lang)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read the languages: %w", err)
	}
	return languages, nil
}

func (r reading) loadGatePolicy(ctx context.Context, projectID uuid.UUID) (policy gatepolicy.Policy, err error) {
	rows, err := r.transaction.QueryContext(ctx, `
		SELECT subtype, strategy_type, strategy_params, min_resolved, min_delta
		FROM project_quality_gate_rules
		WHERE project_id = ? ORDER BY sort_order
	`, projectID)
	if err != nil {
		return gatepolicy.Policy{}, fmt.Errorf("query the quality gate rules: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			policy, err = gatepolicy.Policy{}, fmt.Errorf("close the quality gate rules: %w", closeErr)
		}
	}()

	var rules []gatepolicy.Rule
	for rows.Next() {
		var subtype, strategyType, strategyParams string
		var minResolved sql.NullInt64
		var minDelta sql.NullFloat64
		if err := rows.Scan(&subtype, &strategyType, &strategyParams, &minResolved, &minDelta); err != nil {
			return gatepolicy.Policy{}, fmt.Errorf("scan a quality gate rule: %w", err)
		}
		var conditions []gatepolicy.RuleOption
		if minResolved.Valid {
			conditions = append(conditions, gatepolicy.WithMinResolved(int(minResolved.Int64)))
		}
		if minDelta.Valid {
			conditions = append(conditions, gatepolicy.WithMinDelta(minDelta.Float64))
		}
		rule, err := deserializeRule(subtype, strategyType, strategyParams, conditions...)
		if err != nil {
			return gatepolicy.Policy{}, database.Unreadable("project "+projectID.String(), fmt.Errorf("deserialize strategy %q: %w", strategyType, err))
		}
		rules = append(rules, rule)
	}
	if err := rows.Err(); err != nil {
		return gatepolicy.Policy{}, fmt.Errorf("read the quality gate rules: %w", err)
	}

	built, err := gatepolicy.NewPolicy(rules)
	if err != nil {
		return gatepolicy.Policy{}, database.Unreadable("project "+projectID.String(), fmt.Errorf("build gate policy: %w", err))
	}
	return built, nil
}

func formerBranchesColumn(project projectagg.Project) (string, error) {
	former := project.FormerDefaultBranches()
	names := make([]string, 0, len(former))
	for _, branch := range former {
		names = append(names, branch.String())
	}
	encoded, err := json.Marshal(names)
	if err != nil {
		return "", fmt.Errorf("encode former default branches: %w", err)
	}
	return string(encoded), nil
}

func formerBranchesFrom(column string) ([]valueobjects.Branch, error) {
	var names []string
	if err := json.Unmarshal([]byte(column), &names); err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	branches := make([]valueobjects.Branch, 0, len(names))
	for _, name := range names {
		branch, err := valueobjects.NewBranch(name)
		if err != nil {
			return nil, fmt.Errorf("branch %q: %w", name, err)
		}
		branches = append(branches, branch)
	}
	return branches, nil
}
