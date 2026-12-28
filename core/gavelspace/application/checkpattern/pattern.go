package checkpattern

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/platform/domain/failure"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var ErrInvalidPattern = failure.New("invalid bazel target pattern", failure.Validation)

type Pattern struct {
	value projectvo.TargetPattern
}

func NewPattern(raw string) (Pattern, error) {
	parsed, err := projectvo.NewTargetPattern(strings.TrimSpace(raw))
	if err != nil {
		return Pattern{}, fmt.Errorf("%w: %w", ErrInvalidPattern, err)
	}
	return Pattern{value: parsed}, nil
}

func (p Pattern) String() string { return p.value.String() }
