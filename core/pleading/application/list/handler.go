package list

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/pleading/application/projectids"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Handler struct {
	lister      Finder
	gavelspaces GavelspaceProjects
	verdicts    Verdicts
	keys        ProjectKeys
	projects    projectids.ProjectIDs
}

func NewHandler(lister Finder, gavelspaces GavelspaceProjects, verdicts Verdicts, keys ProjectKeys, projects projectids.ProjectIDs) *Handler {
	if lister == nil {
		panic("query/pleading/list: lister must not be nil")
	}
	if gavelspaces == nil {
		panic("query/pleading/list: gavelspaces must not be nil")
	}
	if verdicts == nil {
		panic("query/pleading/list: verdicts must not be nil")
	}
	if keys == nil {
		panic("query/pleading/list: keys must not be nil")
	}
	if projects == nil {
		panic("query/pleading/list: projects must not be nil")
	}
	return &Handler{lister: lister, gavelspaces: gavelspaces, verdicts: verdicts, keys: keys, projects: projects}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	tenantID := query.TenantID()
	projectID := query.ProjectID()
	if !query.ProjectKey().IsZero() {
		var err error
		projectID, err = h.projects.IDOf(ctx, tenantID, query.ProjectKey())
		if err != nil {
			return Result{}, fmt.Errorf("id of project %s: %w", query.ProjectKey(), err)
		}
	} else if !projectID.IsZero() {
		keys, err := h.keys.KeysOf(ctx, tenantID, []projectvo.ProjectID{projectID})
		if err != nil {
			return Result{}, fmt.Errorf("keys of the project %s to list its pleadings: %w", projectID, err)
		}
		if _, known := keys[projectID.String()]; !known {
			return Result{}, fmt.Errorf("%w: %s", ErrUnknownProject, projectID)
		}
	}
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
	items, total, err := h.lister.ListByProject(ctx, tenantID, projectID, inProjects, query.Limit(), query.Offset())
	if err != nil {
		return Result{}, fmt.Errorf("list the pleadings of project %s: %w", projectID, err)
	}
	if len(items) == 0 {
		return Result{Items: items, Total: total}, nil
	}
	if err := h.attachKeys(ctx, query, items); err != nil {
		return Result{}, err
	}
	if err := h.attachVerdicts(ctx, query, items); err != nil {
		return Result{}, err
	}
	return Result{Items: items, Total: total}, nil
}

func (h *Handler) attachKeys(ctx context.Context, query Query, items []PleadingSummary) error {
	seen := make(map[string]bool, len(items))
	projects := make([]projectvo.ProjectID, 0, len(items))
	for _, item := range items {
		if seen[item.ProjectID] {
			continue
		}
		seen[item.ProjectID] = true
		parsed, err := projectvo.ParseProjectID(item.ProjectID)
		if err != nil {
			return fmt.Errorf("project of pleading %s: %w", item.ID, err)
		}
		projects = append(projects, parsed)
	}
	keys, err := h.keys.KeysOf(ctx, query.TenantID(), projects)
	if err != nil {
		return fmt.Errorf("keys of the projects of the pleadings: %w", err)
	}
	for index := range items {
		key, known := keys[items[index].ProjectID]
		if !known {
			return fmt.Errorf("project %s of pleading %s has no key", items[index].ProjectID, items[index].ID)
		}
		items[index].ProjectKey = key
	}
	return nil
}

func (h *Handler) attachVerdicts(ctx context.Context, query Query, items []PleadingSummary) error {
	runs := make([]ProjectCommit, 0, len(items))
	for _, item := range items {
		runs = append(runs, ProjectCommit{ProjectID: item.ProjectID, CommitSHA: item.CommitSHA, Branch: item.RunBranch})
	}
	gates, err := h.verdicts.VerdictsOf(ctx, query.TenantID(), runs)
	if err != nil {
		return fmt.Errorf("verdicts of the pleadings: %w", err)
	}
	for index := range items {
		gate, judged := gates[ProjectCommit{ProjectID: items[index].ProjectID, CommitSHA: items[index].CommitSHA, Branch: items[index].RunBranch}]
		if !judged {
			continue
		}
		items[index].GateResult = &gate
		items[index].CaseFileID = gate.CaseFileID
	}
	return nil
}
