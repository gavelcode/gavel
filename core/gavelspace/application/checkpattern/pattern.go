package checkpattern

import (
	"fmt"
	"strings"

	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/shared/domain/failure"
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
