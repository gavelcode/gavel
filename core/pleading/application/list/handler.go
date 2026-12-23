package list

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
)

type Handler struct {
	lister      Finder
	gavelspaces GavelspaceProjects
	verdicts    Verdicts
}

func NewHandler(lister Finder, gavelspaces GavelspaceProjects, verdicts Verdicts) *Handler {
	if lister == nil {
		panic("query/pleading/list: lister must not be nil")
	}
	if gavelspaces == nil {
		panic("query/pleading/list: gavelspaces must not be nil")
	}
	if verdicts == nil {
		panic("query/pleading/list: verdicts must not be nil")
	}
	return &Handler{lister: lister, gavelspaces: gavelspaces, verdicts: verdicts}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	tenantID, err := tenant.ParseTenantID(query.TenantID())
	if err != nil {
		return Result{}, fmt.Errorf("tenant id: %w", err)
	}
	var inProjects []string
	if query.Gavelspace() != "" {
		inProjects, err = h.gavelspaces.ProjectIDsOf(ctx, tenantID, query.Gavelspace())
		if err != nil {
			return Result{}, fmt.Errorf("projects of gavelspace %s: %w", query.Gavelspace(), err)
		}
		if len(inProjects) == 0 {
			return Result{}, nil
		}
	}
	items, total, err := h.lister.ListByProject(ctx, tenantID, query.ProjectID(), query.Status(), inProjects, query.Limit(), query.Offset())
	if err != nil {
		return Result{}, err
	}
	if len(items) == 0 {
		return Result{Items: items, Total: total}, nil
	}
	commits := make([]ProjectCommit, 0, len(items))
	for _, item := range items {
		commits = append(commits, ProjectCommit{ProjectID: item.ProjectID, CommitSHA: item.CommitSHA})
	}
	gates, err := h.verdicts.VerdictsOf(ctx, tenantID, commits)
	if err != nil {
		return Result{}, fmt.Errorf("verdicts of the pleadings: %w", err)
	}
	for index := range items {
		if gate, judged := gates[ProjectCommit{ProjectID: items[index].ProjectID, CommitSHA: items[index].CommitSHA}]; judged {
			items[index].GateResult = &gate
		}
	}
	return Result{Items: items, Total: total}, nil
}
