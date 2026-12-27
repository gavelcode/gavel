package list

import (
	"context"
	"fmt"

	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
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
	tenantID := query.TenantID()
	var inProjects []projectvo.ProjectID
	if query.Gavelspace() != "" {
		var err error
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
		commits = append(commits, ProjectCommit{ProjectID: item.ProjectID, CommitSHA: item.CommitSHA, Branch: item.SourceBranch})
	}
	gates, err := h.verdicts.VerdictsOf(ctx, tenantID, commits)
	if err != nil {
		return Result{}, fmt.Errorf("verdicts of the pleadings: %w", err)
	}
	for index := range items {
		if gate, judged := gates[ProjectCommit{ProjectID: items[index].ProjectID, CommitSHA: items[index].CommitSHA, Branch: items[index].SourceBranch}]; judged {
			items[index].GateResult = &gate
		}
	}
	return Result{Items: items, Total: total}, nil
}
