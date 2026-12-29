package validateworkspace

import (
	"fmt"
	"strings"
)

type Query struct {
	workspace   string
	configPath  string
	configGiven bool
}

type QueryOption func(*Query)

func WithConfigPath(path string) QueryOption {
	return func(q *Query) { q.configPath = path }
}

func WithGivenConfigPath(path string) QueryOption {
	return func(q *Query) { q.configPath, q.configGiven = path, true }
}

func NewQuery(workspace string, opts ...QueryOption) (Query, error) {
	if strings.TrimSpace(workspace) == "" {
		return Query{}, fmt.Errorf("%w: workspace must not be empty", ErrInvalidQuery)
	}
	query := Query{workspace: workspace}
	for _, opt := range opts {
		opt(&query)
	}
	if query.configGiven && strings.TrimSpace(query.configPath) == "" {
		return Query{}, fmt.Errorf("%w: the config path was given empty: give the path of the gavel.yaml, or leave --config out", ErrInvalidQuery)
	}
	return query, nil
}

func (q Query) Workspace() string  { return q.workspace }
func (q Query) ConfigPath() string { return q.configPath }
