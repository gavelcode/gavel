package measurenewcode

import (
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/targetscope"
)

type Query struct {
	rawLCOV      []byte
	changedLines map[string][]int
	scope        targetscope.Scope
	workspace    string
	languages    []string
}

func NewQuery(rawLCOV []byte, changedLines map[string][]int, scope targetscope.Scope, workspace string, declaredLanguages []string) (Query, error) {
	if len(rawLCOV) == 0 {
		return Query{}, fmt.Errorf("%w: rawLCOV must not be empty", ErrInvalidQuery)
	}
	if len(changedLines) == 0 {
		return Query{}, fmt.Errorf("%w: changedLines must not be empty", ErrInvalidQuery)
	}
	return Query{rawLCOV: rawLCOV, changedLines: changedLines, scope: scope, workspace: workspace, languages: declaredLanguages}, nil
}

func (c Query) RawLCOV() []byte                { return c.rawLCOV }
func (c Query) ChangedLines() map[string][]int { return c.changedLines }
func (c Query) Scope() targetscope.Scope       { return c.scope }
func (c Query) Workspace() string              { return c.workspace }
func (c Query) DeclaredLanguages() []string    { return c.languages }
