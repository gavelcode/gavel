package parsefindings_test

import (
	"context"

	"github.com/usegavel/gavel/core/casefile/application/parsefindings"
)

type fakeParser struct {
	parsed []parsefindings.Parsed
	err    error
	calls  int
}

func (p *fakeParser) Parse(_ context.Context, _ []byte) ([]parsefindings.Parsed, error) {
	p.calls++
	return p.parsed, p.err
}
