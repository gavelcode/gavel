package loadgavelspace

import (
	"fmt"
	"strings"
)

type Query struct {
	workspace     string
	configPath    string
	projectFilter string
}

func NewQuery(workspace string, opts ...QueryOption) (Query, error) {
	if strings.TrimSpace(workspace) == "" {
		return Query{}, fmt.Errorf("%w: workspace must not be empty", ErrInvalidQuery)
	}
	q := Query{workspace: workspace}
	for _, opt := range opts {
		opt(&q)
	}
	return q, nil
}

type QueryOption func(*Query)

func WithConfigPath(path string) QueryOption {
	return func(q *Query) { q.configPath = path }
}

func WithProjectFilter(name string) QueryOption {
	return func(q *Query) { q.projectFilter = name }
}

func (q Query) Workspace() string     { return q.workspace }
func (q Query) ConfigPath() string    { return q.configPath }
func (q Query) ProjectFilter() string { return q.projectFilter }
