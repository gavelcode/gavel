package validateworkspace

import (
	"fmt"
	"strings"
)

type Query struct {
	workspace  string
	configPath string
}

type QueryOption func(*Query)

func WithConfigPath(path string) QueryOption {
	return func(q *Query) { q.configPath = path }
}

func NewQuery(workspace string, opts ...QueryOption) (Query, error) {
	if strings.TrimSpace(workspace) == "" {
		return Query{}, fmt.Errorf("%w: workspace must not be empty", ErrInvalidQuery)
	}
	query := Query{workspace: workspace}
	for _, opt := range opts {
		opt(&query)
	}
	return query, nil
}

func (q Query) Workspace() string  { return q.workspace }
func (q Query) ConfigPath() string { return q.configPath }
