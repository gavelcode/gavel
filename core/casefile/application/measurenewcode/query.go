package measurenewcode

import (
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/targetscope"
)

type Query struct {
	lines        map[string]map[int]int
	changedLines map[string][]int
	scope        targetscope.Scope
	workspace    string
	languages    []string
}

func NewQuery(lines map[string]map[int]int, changedLines map[string][]int, scope targetscope.Scope, workspace string, declaredLanguages []string) (Query, error) {
	if lines == nil {
		return Query{}, fmt.Errorf("%w: the lines that were read must not be nil", ErrInvalidQuery)
	}
	if len(changedLines) == 0 {
		return Query{}, fmt.Errorf("%w: changedLines must not be empty", ErrInvalidQuery)
	}
	return Query{lines: lines, changedLines: changedLines, scope: scope, workspace: workspace, languages: declaredLanguages}, nil
}

func (c Query) Lines() map[string]map[int]int  { return c.lines }
func (c Query) ChangedLines() map[string][]int { return c.changedLines }
func (c Query) Scope() targetscope.Scope       { return c.scope }
func (c Query) Workspace() string              { return c.workspace }
func (c Query) DeclaredLanguages() []string    { return c.languages }
