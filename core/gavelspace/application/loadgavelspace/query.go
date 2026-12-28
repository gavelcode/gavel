package loadgavelspace

import (
	"fmt"
	"strings"
)

type Query struct {
	workspace     string
	configPath    string
	projectFilter string
	serverAddress string
	serverToken   string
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

func WithServer(address, token string) QueryOption {
	return func(q *Query) { q.serverAddress, q.serverToken = address, token }
}

func (q Query) Workspace() string     { return q.workspace }
func (q Query) ConfigPath() string    { return q.configPath }
func (q Query) ProjectFilter() string { return q.projectFilter }
func (q Query) ServerAddress() string { return q.serverAddress }
func (q Query) ServerToken() string   { return q.serverToken }
