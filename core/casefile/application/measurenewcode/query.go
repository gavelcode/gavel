package measurenewcode

import "fmt"

type Query struct {
	rawLCOV      []byte
	changedLines map[string][]int
}

func NewQuery(rawLCOV []byte, changedLines map[string][]int) (Query, error) {
	if len(rawLCOV) == 0 {
		return Query{}, fmt.Errorf("%w: rawLCOV must not be empty", ErrInvalidQuery)
	}
	if len(changedLines) == 0 {
		return Query{}, fmt.Errorf("%w: changedLines must not be empty", ErrInvalidQuery)
	}
	return Query{rawLCOV: rawLCOV, changedLines: changedLines}, nil
}

func (c Query) RawLCOV() []byte                { return c.rawLCOV }
func (c Query) ChangedLines() map[string][]int { return c.changedLines }
