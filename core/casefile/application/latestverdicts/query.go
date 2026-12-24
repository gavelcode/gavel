package latestverdicts

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
)

type Query struct {
	tenantID    tenant.TenantID
	commits     []ProjectCommit
	withRulings bool
}

func NewQuery(rawTenantID string, commits []ProjectCommit, withRulings bool) (Query, error) {
	if strings.TrimSpace(rawTenantID) == "" {
		return Query{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidQuery)
	}
	tenantID, err := tenant.ParseTenantID(rawTenantID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidQuery, err)
	}
	distinct := make([]ProjectCommit, 0, len(commits))
	seen := make(map[ProjectCommit]struct{}, len(commits))
	for _, commit := range commits {
		if strings.TrimSpace(commit.ProjectID) == "" || strings.TrimSpace(commit.CommitSHA) == "" {
			return Query{}, fmt.Errorf("%w: projectID and commitSHA must not be empty", ErrInvalidQuery)
		}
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
