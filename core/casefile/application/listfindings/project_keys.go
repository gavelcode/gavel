package listfindings

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func NameProjects(ctx context.Context, keys ProjectKeys, tenantID tenant.TenantID, views []FindingView) ([]FindingView, error) {
	if len(views) == 0 {
		return views, nil
	}
	seen := make(map[string]struct{}, len(views))
	projectIDs := make([]projectvo.ProjectID, 0, len(views))
	for _, view := range views {
		if view.ProjectID == "" {
			continue
		}
		if _, dup := seen[view.ProjectID]; dup {
			continue
		}
		seen[view.ProjectID] = struct{}{}
		projectID, err := projectvo.ParseProjectID(view.ProjectID)
		if err != nil {
			return nil, fmt.Errorf("project of a finding: %w", err)
		}
		projectIDs = append(projectIDs, projectID)
	}
	if len(projectIDs) == 0 {
		return views, nil
	}
	found, err := keys.KeysOf(ctx, tenantID, projectIDs)
	if err != nil {
		return nil, fmt.Errorf("project keys: %w", err)
	}
	named := make([]FindingView, len(views))
	for index, view := range views {
		if view.ProjectID != "" {
			view.ProjectKey = found[view.ProjectID]
		}
		named[index] = view
	}
	return named, nil
}
