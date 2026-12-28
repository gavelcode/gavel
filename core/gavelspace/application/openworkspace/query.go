package openworkspace

import (
	"fmt"
	"strings"
)

type Query struct {
	workspace     string
	configPath    string
	project       string
	serverAddress string
	serverToken   string
	toJudge       bool
}

type QueryOption func(*Query)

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

func WithConfigPath(path string) QueryOption {
	return func(q *Query) { q.configPath = path }
}

func WithProject(name string) QueryOption {
	return func(q *Query) { q.project = name }
}

func WithServer(address, token string) QueryOption {
	return func(q *Query) { q.serverAddress, q.serverToken = address, token }
}

func ToJudge() QueryOption {
	return func(q *Query) { q.toJudge = true }
}

func (q Query) Workspace() string     { return q.workspace }
func (q Query) ConfigPath() string    { return q.configPath }
func (q Query) Project() string       { return q.project }
func (q Query) ServerAddress() string { return q.serverAddress }
func (q Query) ServerToken() string   { return q.serverToken }
func (q Query) ToJudge() bool         { return q.toJudge }
