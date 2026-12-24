package parsecoverage_test

import (
	"context"
	"path/filepath"
	"strings"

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
	reads      []string
}

func (c *fakeSourceCode) LanguageOf(file string) string {
	switch strings.TrimPrefix(filepath.Ext(file), ".") {
	case "go":
		return "go"
	case "java":
		return "java"
	case "ts":
		return "typescript"
	case "js":
		return "javascript"
	}
	return ""
}

func (c *fakeSourceCode) CountsAsSource(_, file string) bool { return !c.notSource[file] }

func (c *fakeSourceCode) ExecutableLinesOf(_, file string) []int {
	c.reads = append(c.reads, file)
	return c.executable[file]
}

func newFakeSourceCode() *fakeSourceCode {
	return &fakeSourceCode{executable: map[string][]int{}, notSource: map[string]bool{}}
}
