package valueobjects

import (
	"fmt"
	"regexp"
)

var targetPatternRegex = regexp.MustCompile(`^//([a-zA-Z0-9][a-zA-Z0-9._/-]*(\.\.\.|(:[a-zA-Z0-9._-]+))?|\.\.\.)$`)

type TargetPattern struct {
	value string
}

func NewTargetPattern(value string) (TargetPattern, error) {
	if !targetPatternRegex.MatchString(value) {
		return TargetPattern{}, fmt.Errorf("%w: targetPattern must be a valid Bazel pattern (e.g. //pkg/...)", ErrInvalidProject)
	}
	return TargetPattern{value: value}, nil
}

func WholeRepository() TargetPattern { return TargetPattern{value: "//..."} }

func (pattern TargetPattern) String() string { return pattern.value }

func (pattern TargetPattern) IsZero() bool { return pattern.value == "" }

func (pattern TargetPattern) Equal(other TargetPattern) bool { return pattern.value == other.value }
