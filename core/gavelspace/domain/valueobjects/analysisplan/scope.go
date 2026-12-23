package analysisplan

import (
	"fmt"
	"slices"
	"strings"

	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Scope struct {
	pattern  valueobjects.TargetPattern
	excludes []valueobjects.TargetPattern
}

func NewScope(pattern valueobjects.TargetPattern, excludes []valueobjects.TargetPattern) (Scope, error) {
	if pattern.IsZero() {
		return Scope{}, fmt.Errorf("%w: targetPattern must not be empty", valueobjects.ErrInvalidProject)
	}
	within := strings.TrimSuffix(pattern.String(), "...")
	for _, exclude := range excludes {
		if exclude.IsZero() {
			return Scope{}, fmt.Errorf("%w: exclude must not be empty", valueobjects.ErrInvalidProject)
		}
		if !strings.HasPrefix(exclude.String(), within) {
			return Scope{}, fmt.Errorf("%w: exclude %q must resolve within %q", valueobjects.ErrInvalidProject, exclude.String(), pattern.String())
		}
	}
	return Scope{pattern: pattern, excludes: slices.Clone(excludes)}, nil
}

func (scope Scope) Pattern() valueobjects.TargetPattern { return scope.pattern }

func (scope Scope) Excludes() []valueobjects.TargetPattern {
	copied := make([]valueobjects.TargetPattern, len(scope.excludes))
	copy(copied, scope.excludes)
	return copied
}
