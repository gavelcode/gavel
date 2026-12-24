package targetscope

import (
	"path"
	"regexp"
	"strings"
)

type Scope struct {
	patterns              []string
	excludes              []string
	instrumentationFilter string
}

type Option func(*Scope)

func WithInstrumentationFilter(filter string) Option {
	return func(scope *Scope) { scope.instrumentationFilter = filter }
}

func New(pattern string, excludes []string, opts ...Option) Scope {
	return Of([]string{pattern}, excludes, opts...)
}

func Of(patterns, excludes []string, opts ...Option) Scope {
	scope := Scope{patterns: append([]string(nil), patterns...), excludes: append([]string(nil), excludes...)}
	for _, opt := range opts {
		opt(&scope)
	}
	return scope
}

func (scope Scope) InstrumentationFilter() string {
	if scope.instrumentationFilter != "" {
		return scope.instrumentationFilter
	}
	var expressions []string
	for _, pattern := range scope.patterns {
		if expression := labelExpression(pattern, false); expression != "" {
			expressions = append(expressions, expression)
		}
	}
	for _, exclude := range scope.excludes {
		if expression := labelExpression(exclude, true); expression != "" {
			expressions = append(expressions, "-"+expression)
		}
	}
	return strings.Join(expressions, ",")
}

func labelExpression(pattern string, exactTargets bool) string {
	if pattern == "" {
		return ""
	}
	if strings.HasSuffix(pattern, "...") {
		prefix := strings.TrimSuffix(pattern, "...")
		if strings.HasSuffix(prefix, "//") {
			return "^" + regexp.QuoteMeta(prefix)
		}
		return "^" + regexp.QuoteMeta(strings.TrimSuffix(prefix, "/")) + "[/:]"
	}
	pkg, name := pattern, ""
	if index := strings.LastIndex(pattern, ":"); index >= 0 {
		pkg, name = pattern[:index], pattern[index+1:]
	}
	if exactTargets && name != "" && name != "all" && name != "*" {
		return "^" + regexp.QuoteMeta(pkg+":"+name) + "$"
	}
	return "^" + regexp.QuoteMeta(pkg) + ":"
}

func (scope Scope) Narrow(targets []string) []string {
	var narrowed []string
	for _, target := range targets {
		if scope.ContainsTarget(target) && !scope.excludesTarget(target) {
			narrowed = append(narrowed, target)
		}
	}
	return narrowed
}

func (scope Scope) ContainsTarget(target string) bool {
	for _, pattern := range scope.patterns {
		if matchesTarget(target, pattern) {
			return true
		}
	}
	return false
}

type PackageOwner func(file string) (string, bool)

func (scope Scope) HasFile(file string, owner PackageOwner) bool {
	pkg, known := ownerOf(file, owner)
	if !scope.containsPackage(pkg, known) {
		return false
	}
	for _, exclude := range scope.excludes {
		if strings.HasSuffix(exclude, "...") && packageMatches(pkg, exclude) {
			return false
		}
	}
	return scope.instrumented(file, pkg)
}

func ownerOf(file string, owner PackageOwner) (string, bool) {
	if owner != nil {
		if dir, known := owner(file); known {
			return "//" + dir, true
		}
		return packageOfFile(file), false
	}
	return packageOfFile(file), true
}

func (scope Scope) containsPackage(pkg string, ownerKnown bool) bool {
	for _, pattern := range scope.patterns {
		if strings.HasSuffix(pattern, "...") {
			if packageMatches(pkg, pattern) {
				return true
			}
			continue
		}
		if !ownerKnown || packageMatches(pkg, pattern) {
			return true
		}
	}
	return false
}

func (scope Scope) excludesTarget(target string) bool {
	for _, exclude := range scope.excludes {
		if matchesTarget(target, exclude) {
			return true
		}
	}
	return false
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
		if exclusion.MatchString(pkg) {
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

func packageOf(target string) string {
	if i := strings.LastIndex(target, ":"); i >= 0 {
		return target[:i]
	}
	return target
}

func packageOfFile(file string) string {
	dir := path.Dir(file)
	if dir == "." {
		dir = ""
	}
	return "//" + dir
}

func withinPackages(pkg, pattern string) bool {
	base := strings.TrimSuffix(strings.TrimSuffix(pattern, "..."), "/")
	return pkg == base || strings.HasPrefix(pkg, base+"/")
}

func matchesTarget(target, pattern string) bool {
	if !strings.HasSuffix(pattern, "...") {
		return target == pattern
	}
	return withinPackages(packageOf(target), pattern)
}

func packageMatches(pkg, pattern string) bool {
	if strings.HasSuffix(pattern, "...") {
		return withinPackages(pkg, pattern)
	}
	return packageOf(pattern) == pkg
}
