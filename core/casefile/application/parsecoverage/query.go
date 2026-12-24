package parsecoverage

import (
	"fmt"
	"strings"
)

type Query struct {
	data      []byte
	format    string
	source    string
	workspace string
	declared  []string
}

type QueryOption func(*Query)

func WithSources(workspace string, declaredLanguages []string) QueryOption {
	return func(q *Query) {
		q.workspace = workspace
		q.declared = append([]string(nil), declaredLanguages...)
	}
}

func NewQuery(data []byte, format, source string, opts ...QueryOption) (Query, error) {
	if len(data) == 0 {
		return Query{}, fmt.Errorf("%w: data must not be empty", ErrInvalidQuery)
	}
	if strings.TrimSpace(format) == "" {
		return Query{}, fmt.Errorf("%w: format must not be empty", ErrInvalidQuery)
	}
	if strings.TrimSpace(source) == "" {
		return Query{}, fmt.Errorf("%w: source must not be empty", ErrInvalidQuery)
	}
	copied := make([]byte, len(data))
	copy(copied, data)
	query := Query{
		data:   copied,
		format: format,
		source: source,
	}
	for _, opt := range opts {
		opt(&query)
	}
	return query, nil
}

func (c Query) Data() []byte {
	copied := make([]byte, len(c.data))
	copy(copied, c.data)
	return copied
}
func (c Query) Format() string    { return c.format }
func (c Query) Source() string    { return c.source }
func (c Query) Workspace() string { return c.workspace }
func (c Query) DeclaredLanguages() []string {
	return append([]string(nil), c.declared...)
}
