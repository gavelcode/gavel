package listserverruns

import (
	"fmt"
	"strings"
)

type Query struct {
	project     string
	limit       int
	branch      string
	allBranches bool
}

type QueryOption func(*Query)

func WithBranch(branch string) QueryOption {
	return func(q *Query) { q.branch = branch }
}

func WithAllBranches() QueryOption {
	return func(q *Query) { q.allBranches = true }
}

func NewQuery(project string, limit int, opts ...QueryOption) (Query, error) {
	if strings.TrimSpace(project) == "" {
		return Query{}, fmt.Errorf("%w: project must not be empty", ErrInvalidQuery)
	}
	if limit < 1 {
		return Query{}, fmt.Errorf("%w: limit must be at least 1, got %d", ErrInvalidQuery, limit)
	}
	query := Query{project: project, limit: limit}
	for _, opt := range opts {
		opt(&query)
	}
	if strings.TrimSpace(query.branch) != "" && query.allBranches {
		return Query{}, fmt.Errorf("%w: a branch and every branch cannot be asked together", ErrInvalidQuery)
	}
	return query, nil
}

func (q Query) Project() string   { return q.project }
func (q Query) Limit() int        { return q.limit }
func (q Query) Branch() string    { return q.branch }
func (q Query) AllBranches() bool { return q.allBranches }
