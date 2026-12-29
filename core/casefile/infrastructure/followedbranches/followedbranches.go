package followedbranches

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/listfindings"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/getfollowedbranches"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var _ listfindings.FollowedBranches = (*Resolver)(nil)

type Resolver struct {
	followed *getfollowedbranches.Handler
}

func New(followed *getfollowedbranches.Handler) *Resolver {
	if followed == nil {
		panic("followedbranches: getfollowedbranches handler must not be nil")
	}
	return &Resolver{followed: followed}
}

func (r *Resolver) FollowedBranchesOf(ctx context.Context, tenantID tenant.TenantID, projectIDs []projectvo.ProjectID) ([]listfindings.ProjectBranch, error) {
	raw := make([]string, 0, len(projectIDs))
	for _, projectID := range projectIDs {
		raw = append(raw, projectID.String())
	}
	query, err := getfollowedbranches.NewQuery(tenantID.String(), raw)
	if err != nil {
		return nil, fmt.Errorf("followed branches query: %w", err)
	}
	result, err := r.followed.Execute(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("branches followed by the projects: %w", err)
	}
	translated := make([]listfindings.ProjectBranch, 0, len(result.Followed))
	for _, pair := range result.Followed {
		branch, err := casefilevo.NewBranch(pair.Branch)
		if err != nil {
			continue
		}
		former := make([]casefilevo.Branch, 0, len(pair.Former))
		for _, name := range pair.Former {
			if formerBranch, formerErr := casefilevo.NewBranch(name); formerErr == nil {
				former = append(former, formerBranch)
			}
		}
		translated = append(translated, listfindings.ProjectBranch{ProjectID: pair.ProjectID, Branch: branch, Former: former})
	}
	return translated, nil
}
