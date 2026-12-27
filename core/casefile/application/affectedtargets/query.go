package affectedtargets

import (
	"fmt"
	"strings"
)

type Query struct {
	workspace string
	files     []string
}

func NewQuery(workspace string, files []string) (Query, error) {
	if strings.TrimSpace(workspace) == "" {
		return Query{}, fmt.Errorf("%w: workspace must not be empty", ErrInvalidQuery)
	}
	if len(files) == 0 {
		return Query{}, fmt.Errorf("%w: at least one file is required", ErrInvalidQuery)
	}
	return Query{workspace: workspace, files: files}, nil
}

func (q Query) Workspace() string { return q.workspace }
func (q Query) Files() []string   { return q.files }
