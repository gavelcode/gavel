package latestverdicts

import (
	"fmt"
	"strings"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Query struct {
	tenantID    tenant.TenantID
	commits     []ProjectCommit
	withRulings bool
}

type AskedCommit struct {
	ProjectID string
	CommitSHA string
	Branch    string
}

func NewQuery(rawTenantID string, asked []AskedCommit, withRulings bool) (Query, error) {
	if strings.TrimSpace(rawTenantID) == "" {
		return Query{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidQuery)
	}
	tenantID, err := tenant.ParseTenantID(rawTenantID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidQuery, err)
	}
	distinct := make([]ProjectCommit, 0, len(asked))
	seen := make(map[ProjectCommit]struct{}, len(asked))
	for _, item := range asked {
		if strings.TrimSpace(item.ProjectID) == "" || strings.TrimSpace(item.CommitSHA) == "" {
			return Query{}, fmt.Errorf("%w: projectID and commitSHA must not be empty", ErrInvalidQuery)
		}
		projectID, err := projectvo.ParseProjectID(item.ProjectID)
		if err != nil {
			return Query{}, fmt.Errorf("%w: project id %q: %w", ErrInvalidQuery, item.ProjectID, err)
		}
		branch, err := casefilevo.NewBranch(item.Branch)
		if err != nil {
			return Query{}, fmt.Errorf("%w: branch of commit %q: %w", ErrInvalidQuery, item.CommitSHA, err)
		}
		commit := ProjectCommit{ProjectID: projectID, CommitSHA: item.CommitSHA, Branch: branch}
		if _, duplicate := seen[commit]; duplicate {
			continue
		}
		seen[commit] = struct{}{}
		distinct = append(distinct, commit)
	}
	return Query{tenantID: tenantID, commits: distinct, withRulings: withRulings}, nil
}

func (q Query) TenantID() tenant.TenantID { return q.tenantID }
func (q Query) Commits() []ProjectCommit  { return q.commits }
func (q Query) WithRulings() bool         { return q.withRulings }
