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
		return Scope{}, fmt.Errorf("%w: target_pattern must not be empty", ErrInvalidProject)
	}
	for _, exclude := range excludes {
		if exclude.IsZero() {
			return Scope{}, fmt.Errorf("%w: exclude must not be empty", ErrInvalidProject)
		}
		if !pattern.Contains(exclude) {
			return Scope{}, fmt.Errorf("%w: exclude %q must resolve within %q", ErrInvalidProject, exclude.String(), pattern.String())
		}
	}
	return Scope{pattern: pattern, excludes: slices.Clone(excludes)}, nil
}

func ParseScope(pattern string, excludes []string) (Scope, error) {
	parsed, err := NewTargetPattern(pattern)
	if err != nil {
		return Scope{}, fmt.Errorf("pattern %q: %w", pattern, err)
	}
	parsedExcludes := make([]TargetPattern, 0, len(excludes))
	for _, each := range excludes {
		exclude, err := NewTargetPattern(each)
		if err != nil {
			return Scope{}, fmt.Errorf("exclude %q: %w", each, err)
		}
		parsedExcludes = append(parsedExcludes, exclude)
	}
	return NewScope(parsed, parsedExcludes)
}

func (scope Scope) Pattern() TargetPattern { return scope.pattern }

func (scope Scope) Excludes() []TargetPattern { return slices.Clone(scope.excludes) }

func (scope Scope) Equal(other Scope) bool {
	if !scope.pattern.Equal(other.pattern) || len(scope.excludes) != len(other.excludes) {
		return false
	}
	return slices.Equal(sortedStrings(scope.excludes), sortedStrings(other.excludes))
}

func sortedStrings(patterns []TargetPattern) []string {
	names := make([]string, 0, len(patterns))
	for _, pattern := range patterns {
		names = append(names, pattern.String())
	}
	slices.Sort(names)
	return names
}

func (scope Scope) HasTarget(label string) bool {
	if !scope.pattern.CoversTarget(label) {
		return false
	}
	for _, exclude := range scope.excludes {
		if exclude.CoversTarget(label) {
			return false
		}
	}
	return true
}

func (scope Scope) HasPackage(directory string) bool {
	if !scope.pattern.TouchesPackage(directory) {
		return false
	}
	for _, exclude := range scope.excludes {
		if exclude.CoversPackage(directory) {
			return false
		}
	}
	return true
}

func (scope Scope) HasFile(file string) bool {
	directory := directoryOf(file)
	if !isWithin(directory, scope.pattern.Directory()) {
		return false
	}
	for _, exclude := range scope.excludes {
		if exclude.CoversPackage(directory) {
			return false
		}
	}
	return true
}

func directoryOf(file string) string {
	if index := strings.LastIndex(file, "/"); index >= 0 {
		return file[:index]
	}
	return ""
}
