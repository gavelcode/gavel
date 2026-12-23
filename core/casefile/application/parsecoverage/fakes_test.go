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
