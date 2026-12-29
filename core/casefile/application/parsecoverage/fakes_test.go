package parsecoverage_test

import (
	"context"

	"github.com/usegavel/gavel/core/casefile/application/parsecoverage"
)

type fakeParser struct {
	parsed parsecoverage.Parsed
	err    error
	calls  int
	data   []byte
}

func (p *fakeParser) Parse(_ context.Context, data []byte) (parsecoverage.Parsed, error) {
	p.calls++
	p.data = data
	return p.parsed, p.err
}

type fakeSourceCode struct {
	executable map[string][]int
	notSource  map[string]bool
	held       map[string]bool
	reads      []string
}

func (c *fakeSourceCode) HoldsFile(_, file string) bool { return c.held[file] }

func (c *fakeSourceCode) DeclaresItselfGenerated(_, file string) bool { return c.notSource[file] }

func (c *fakeSourceCode) ExecutableLinesOf(_, file string) []int {
	c.reads = append(c.reads, file)
	return c.executable[file]
}

func newFakeSourceCode() *fakeSourceCode {
	return &fakeSourceCode{executable: map[string][]int{}, notSource: map[string]bool{}, held: map[string]bool{}}
}
