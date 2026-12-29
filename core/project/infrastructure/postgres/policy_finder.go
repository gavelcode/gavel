package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var _ getpolicy.Finder = (*PolicyFinder)(nil)

type PolicyFinder struct {
	db *database.DB
}

func NewPolicyFinder(db *database.DB) *PolicyFinder {
	return &PolicyFinder{db: db}
}

func (f *PolicyFinder) Policy(ctx context.Context, tenantID tenant.TenantID, projectID valueobjects.ProjectID) (getpolicy.Result, error) {
	var found getpolicy.Result
	err := database.ReadInOneView(ctx, f.db, "the policy of project "+projectID.String(), func(transaction *database.Tx) error {
		var err error
		found, err = policyIn(ctx, transaction, tenantID, projectID)
		return err
	})
	if err != nil {
		return getpolicy.Result{}, fmt.Errorf("read the policy of project %s: %w", projectID, err)
	}
	return found, nil
}

func policyIn(ctx context.Context, transaction *database.Tx, tenantID tenant.TenantID, projectID valueobjects.ProjectID) (getpolicy.Result, error) {
	var name, branch, formerColumn string
	err := transaction.QueryRowContext(ctx,
		"SELECT name, default_branch, former_default_branches FROM projects WHERE id = ? AND tenant_id = ?",
		projectID.UUID(), tenantID.UUID()).Scan(&name, &branch, &formerColumn)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return getpolicy.Result{}, fmt.Errorf("%w: %s", projectagg.ErrProjectNotFound, projectID)
		}
		return getpolicy.Result{}, fmt.Errorf("scan project policy: %w", err)
	}
	what := "project " + projectID.String()
	parsedName, err := valueobjects.ReconstituteName(name)
	if err != nil {
		return getpolicy.Result{}, database.Unreadable(what, fmt.Errorf("name: %w", err))
	}
	defaultBranch, err := valueobjects.NewBranch(branch)
	if err != nil {
		return getpolicy.Result{}, database.Unreadable(what, fmt.Errorf("default branch: %w", err))
	}
	former, err := formerBranchesFrom(formerColumn)
	if err != nil {
		return getpolicy.Result{}, database.Unreadable(what, fmt.Errorf("former default branches: %w", err))
	}
	policy, err := reading{transaction: transaction}.loadGatePolicy(ctx, projectID.UUID())
	if err != nil {
		return getpolicy.Result{}, fmt.Errorf("load quality gate of project %s: %w", projectID, err)
	}
	formerNames := make([]string, 0, len(former))
	for _, branch := range former {
		formerNames = append(formerNames, branch.String())
	}
	return getpolicy.Result{
		ProjectID:             projectID.String(),
		Name:                  parsedName.String(),
		DefaultBranch:         defaultBranch.String(),
		FormerDefaultBranches: formerNames,
		GateRules:             getpolicy.GateRulesOf(policy),
	}, nil
}
