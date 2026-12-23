package listserverruns

import (
	"fmt"
	"strings"
)

type Query struct {
	project string
	limit   int
}

func NewQuery(project string, limit int) (Query, error) {
	if strings.TrimSpace(project) == "" {
		return Query{}, fmt.Errorf("%w: project must not be empty", ErrInvalidQuery)
	}
	return Query{project: project, limit: limit}, nil
}

func (q Query) Project() string { return q.project }
func (q Query) Limit() int      { return q.limit }
