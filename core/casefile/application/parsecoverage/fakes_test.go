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
	unreadable map[string]error
	testLines  map[string][]int
	reads      []string
}

func (c *fakeSourceCode) TestLinesOf(_, file string) ([]int, error) {
	return c.testLines[file], nil
}

func (c *fakeSourceCode) HoldsFile(_, file string) bool { return c.held[file] }

func (c *fakeSourceCode) DeclaresItselfGenerated(_, file string) (bool, error) {
	return c.notSource[file], c.unreadable[file]
}

func (c *fakeSourceCode) ExecutableLinesOf(_, file string) ([]int, error) {
	c.reads = append(c.reads, file)
	return c.executable[file], c.unreadable[file]
}

func newFakeSourceCode() *fakeSourceCode {
	return &fakeSourceCode{executable: map[string][]int{}, notSource: map[string]bool{}, held: map[string]bool{}, testLines: map[string][]int{}}
}
