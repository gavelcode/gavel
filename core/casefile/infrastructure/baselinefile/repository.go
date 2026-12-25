package baselinefile

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	casefilerepo "github.com/usegavel/gavel/core/casefile/domain/repositories"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var _ casefilerepo.BaselineRepository = (*Repository)(nil)

type Repository struct {
	workspace string
	policies  *getpolicy.Handler
	mu        sync.Mutex
	process   *memory.BaselineRepository
}

func NewRepository(workspace string, policies *getpolicy.Handler) *Repository {
	if policies == nil {
		panic("baselinefile: getpolicy handler must not be nil")
	}
	return &Repository{workspace: workspace, policies: policies, process: memory.NewBaselineRepository()}
}

func (r *Repository) Save(ctx context.Context, toSave baseline.Baseline) error {
	return r.persist(ctx, toSave, true)
}

func (r *Repository) Stage(ctx context.Context, staged baseline.Baseline) error {
	return r.persist(ctx, staged, false)
}

func (r *Repository) persist(ctx context.Context, toSave baseline.Baseline, record bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	projectName, onDefaultBranch, err := r.locate(ctx, toSave.TenantID(), toSave.ProjectID(), toSave.Branch())
	if err != nil {
		return err
	}
	if !onDefaultBranch {
		if err := r.process.Save(ctx, toSave); err != nil {
			return fmt.Errorf("save baseline: %w", err)
		}
		return nil
	}
	if record {
		if err := r.hydrate(ctx, toSave.TenantID(), toSave.ProjectID(), toSave.Branch(), projectName); err != nil {
			return fmt.Errorf("load baseline files: %w", err)
		}
	}
	if err := r.process.Save(ctx, toSave); err != nil {
		return fmt.Errorf("save baseline: %w", err)
	}
	if !record {
		return nil
	}
	if err := writeFiles(r.workspace, projectName, toSave.Standing()); err != nil {
		return fmt.Errorf("write baseline files of %s: %w", projectName, err)
	}
	return nil
}

func (r *Repository) FindByBranch(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, branch casefilevo.Branch) (baseline.Baseline, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	projectName, onDefaultBranch, err := r.locate(ctx, tenantID, projectID, branch)
	if err != nil {
		return baseline.Baseline{}, fmt.Errorf("locate baseline: %w", err)
	}
	if onDefaultBranch {
		if err := r.hydrate(ctx, tenantID, projectID, branch, projectName); err != nil {
			return baseline.Baseline{}, fmt.Errorf("load baseline files: %w", err)
		}
	}
	found, err := r.process.FindByBranch(ctx, tenantID, projectID, branch)
	if err != nil {
		return baseline.Baseline{}, fmt.Errorf("find baseline: %w", err)
	}
	return found, nil
}

func (r *Repository) locate(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, branch casefilevo.Branch) (string, bool, error) {
	query, err := getpolicy.NewQuery(tenantID.String(), projectID.String())
	if err != nil {
		return "", false, fmt.Errorf("policy query: %w", err)
	}
	published, err := r.policies.Execute(ctx, query)
	if err != nil {
		return "", false, fmt.Errorf("get project policy: %w", err)
	}
	return published.Name, branch.String() == published.DefaultBranch, nil
}

func (r *Repository) hydrate(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, branch casefilevo.Branch, projectName string) error {
	_, err := r.process.FindByBranch(ctx, tenantID, projectID, branch)
	if err == nil {
		return nil
	}
	if !errors.Is(err, baseline.ErrBaselineNotFound) {
		return fmt.Errorf("find baseline: %w", err)
	}
	stored, found, err := readFiles(r.workspace, projectName)
	if err != nil {
		return fmt.Errorf("read baseline files of %s: %w", projectName, err)
	}
	if !found {
		return nil
	}
	seeded, err := baseline.Seed(tenantID, projectID, branch, stored)
	if err != nil {
		return fmt.Errorf("seed baseline: %w", err)
	}
	if err := r.process.Save(ctx, seeded); err != nil {
		return fmt.Errorf("save baseline: %w", err)
	}
	return nil
}
