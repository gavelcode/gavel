package latestverdicts

import (
	"fmt"
	"strings"
)

type Query struct {
	tenantID    string
	commits     []ProjectCommit
	withRulings bool
}

func NewQuery(tenantID string, commits []ProjectCommit, withRulings bool) (Query, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Query{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidQuery)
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

func (q Query) TenantID() string         { return q.tenantID }
func (q Query) Commits() []ProjectCommit { return q.commits }
func (q Query) WithRulings() bool        { return q.withRulings }
