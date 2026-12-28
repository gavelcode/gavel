package targetscope

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Scope struct {
	patterns              []projectvo.TargetPattern
	scopes                []projectvo.Scope
	excludes              []projectvo.TargetPattern
	instrumentationFilter string
}

func ParsePatterns(values []string) ([]projectvo.TargetPattern, error) {
	parsed := make([]projectvo.TargetPattern, 0, len(values))
	for _, value := range values {
		pattern, err := projectvo.NewTargetPattern(value)
		if err != nil {
			return nil, fmt.Errorf("pattern %q: %w", value, err)
		}
		parsed = append(parsed, pattern)
	}
	return parsed, nil
}

func OfTargets(targets []string) (Scope, error) {
	var included, excluded []string
	for _, target := range targets {
		if exclude, marked := strings.CutPrefix(target, "-"); marked {
			excluded = append(excluded, exclude)
			continue
		}
		included = append(included, target)
	}
	patterns, err := ParsePatterns(included)
	if err != nil {
		return Scope{}, fmt.Errorf("read the targets to analyse: %w", err)
	}
	excludes, err := ParsePatterns(excluded)
	if err != nil {
		return Scope{}, fmt.Errorf("read the targets to leave out: %w", err)
	}
	return Of(patterns, excludes), nil
}

type Option func(*Scope)

func WithInstrumentationFilter(filter string) Option {
	return func(scope *Scope) { scope.instrumentationFilter = filter }
}

func New(pattern projectvo.TargetPattern, excludes []projectvo.TargetPattern, opts ...Option) Scope {
	return Of([]projectvo.TargetPattern{pattern}, excludes, opts...)
}

func Of(patterns, excludes []projectvo.TargetPattern, opts ...Option) Scope {
	scope := Scope{patterns: slices.Clone(patterns), excludes: slices.Clone(excludes)}
	for _, pattern := range patterns {
		if inside, ok := excludesWithin(pattern, excludes); ok {
			if each, err := projectvo.NewScope(pattern, inside); err == nil {
				scope.scopes = append(scope.scopes, each)
			}
		}
	}
	for _, opt := range opts {
		opt(&scope)
	}
	return scope
}

func excludesWithin(pattern projectvo.TargetPattern, excludes []projectvo.TargetPattern) ([]projectvo.TargetPattern, bool) {
	var inside []projectvo.TargetPattern
	for _, exclude := range excludes {
		if exclude.Contains(pattern) {
			return nil, false
		}
		if pattern.Contains(exclude) {
			inside = append(inside, exclude)
		}
	}
	return inside, true
}

func (scope Scope) InstrumentationFilter() string {
	if scope.instrumentationFilter != "" {
		return scope.instrumentationFilter
	}
	var expressions []string
	for _, pattern := range scope.patterns {
		if expression := inclusionExpression(pattern); expression != "" {
			expressions = append(expressions, expression)
		}
	}
	for _, exclude := range scope.excludes {
		if expression := exclusionExpression(exclude); expression != "" {
			expressions = append(expressions, "-"+expression)
		}
	}
	return strings.Join(expressions, ",")
}

func inclusionExpression(pattern projectvo.TargetPattern) string {
	if pattern.IsZero() {
		return ""
	}
	if pattern.IsRecursive() {
		return recursiveExpression(pattern.Directory())
	}
	return "^" + regexp.QuoteMeta("//"+pattern.Directory()) + ":"
}

func exclusionExpression(pattern projectvo.TargetPattern) string {
	if pattern.IsZero() {
		return ""
	}
	if name, single := pattern.SingleTarget(); single {
		return "^" + regexp.QuoteMeta("//"+pattern.Directory()+":"+name) + "$"
	}
	return inclusionExpression(pattern)
}

func recursiveExpression(directory string) string {
	if directory == "" {
		return "^//"
	}
	return "^" + regexp.QuoteMeta("//"+directory) + "[/:]"
}

func (scope Scope) Narrow(targets []string) []string {
	var narrowed []string
	for _, target := range targets {
		if scope.hasTarget(target) {
			narrowed = append(narrowed, target)
		}
	}
	return narrowed
}

func (scope Scope) hasTarget(target string) bool {
	for _, each := range scope.scopes {
		if each.HasTarget(target) {
			return true
		}
	}
	return false
}

func (scope Scope) ContainsTarget(target string) bool {
	for _, pattern := range scope.patterns {
		if pattern.CoversTarget(target) {
			return true
		}
	}
	return false
}

type PackageOwner func(file string) (string, bool)

func (scope Scope) HasFile(file string, owner PackageOwner) bool {
	directory, known := ownerOf(file, owner)
	if !scope.hasFileIn(file, directory, known) {
		return false
	}
	return scope.instrumented(file, "//"+directory)
}

func (scope Scope) hasFileIn(file, directory string, ownerKnown bool) bool {
	for _, each := range scope.scopes {
		if ownerKnown && each.HasPackage(directory) {
			return true
		}
		if !ownerKnown && each.HasFile(file) {
			return true
		}
	}
	return false
}

func ownerOf(file string, owner PackageOwner) (string, bool) {
	if owner != nil {
		if dir, known := owner(file); known {
			return dir, true
		}
		return directoryOfFile(file), false
	}
	return directoryOfFile(file), true
}

func directoryOfFile(file string) string {
	dir := path.Dir(file)
	if dir == "." {
		return ""
	}
	return dir
}

func (scope Scope) instrumented(file, pkg string) bool {
	if scope.instrumentationFilter == "" {
		return true
	}
	var inclusions, exclusions []*regexp.Regexp
	for _, expression := range splitFilter(scope.instrumentationFilter) {
		if expression == "" {
			continue
		}
		excluded := strings.HasPrefix(expression, "-")
		compiled, err := regexp.Compile(strings.TrimPrefix(expression, "-"))
		if err != nil {
			return true
		}
		if excluded {
			exclusions = append(exclusions, compiled)
		} else {
			inclusions = append(inclusions, compiled)
		}
	}
	for _, exclusion := range exclusions {
		if exclusion.MatchString(pkg) || exclusion.MatchString(pkg+":") {
			return false
		}
	}
	if len(inclusions) == 0 {
		return true
	}
	stem := strings.TrimSuffix(path.Base(file), path.Ext(file))
	for _, label := range []string{pkg, pkg + ":" + path.Base(pkg), pkg + ":" + stem} {
		for _, inclusion := range inclusions {
			if inclusion.MatchString(label) {
				return true
			}
		}
	}
	return false
}

func splitFilter(filter string) []string {
	var parts []string
	var current strings.Builder
	for index := 0; index < len(filter); index++ {
		switch {
		case filter[index] == '\\' && index+1 < len(filter) && filter[index+1] == ',':
			current.WriteByte(',')
			index++
		case filter[index] == ',':
			parts = append(parts, current.String())
			current.Reset()
		default:
			current.WriteByte(filter[index])
		}
	}
	return append(parts, current.String())
}
