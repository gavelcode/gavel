package loadgavelspace

import (
	"fmt"
	"strings"
)

type Query struct {
	workspace     string
	configPath    string
	configGiven   bool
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
	if q.configGiven && strings.TrimSpace(q.configPath) == "" {
		return Query{}, fmt.Errorf("%w: the config path was given empty: give the path of the gavel.yaml, or leave --config out", ErrInvalidQuery)
	}
	return q, nil
}

type QueryOption func(*Query)

func WithConfigPath(path string) QueryOption {
	return func(q *Query) { q.configPath = path }
}

func WithGivenConfigPath(path string) QueryOption {
	return func(q *Query) { q.configPath, q.configGiven = path, true }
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
