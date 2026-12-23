package valueobjects

import (
	"fmt"
	"slices"
	"strings"
)

type Scope struct {
	pattern  TargetPattern
	excludes []TargetPattern
}

func NewScope(pattern TargetPattern, excludes []TargetPattern) (Scope, error) {
	if pattern.IsZero() {
		return Scope{}, fmt.Errorf("%w: targetPattern must not be empty", ErrInvalidProject)
	}
	within := strings.TrimSuffix(pattern.String(), "...")
	for _, exclude := range excludes {
		if exclude.IsZero() {
			return Scope{}, fmt.Errorf("%w: exclude must not be empty", ErrInvalidProject)
		}
		if !strings.HasPrefix(exclude.String(), within) {
			return Scope{}, fmt.Errorf("%w: exclude %q must resolve within %q", ErrInvalidProject, exclude.String(), pattern.String())
		}
	}
	return Scope{pattern: pattern, excludes: slices.Clone(excludes)}, nil
}

func (scope Scope) Retarget(pattern TargetPattern) (Scope, error) {
	return NewScope(pattern, scope.excludes)
}

func (scope Scope) Pattern() TargetPattern { return scope.pattern }

func (scope Scope) Excludes() []TargetPattern {
	copied := make([]TargetPattern, len(scope.excludes))
	copy(copied, scope.excludes)
	return copied
}
