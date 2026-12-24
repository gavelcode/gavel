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

func (scope Scope) HasFile(file string) bool {
	pkg := packageOfFile(file)
	if !scope.containsPackage(pkg) {
		return false
	}
	for _, exclude := range scope.excludes {
		if strings.HasSuffix(exclude, "...") && packageMatches(pkg, exclude) {
			return false
		}
	}
	return scope.instrumented(file)
}

func (scope Scope) containsPackage(pkg string) bool {
	for _, pattern := range scope.patterns {
		if packageMatches(pkg, pattern) {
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

func (scope Scope) instrumented(file string) bool {
	if scope.instrumentationFilter == "" {
		return true
	}
	filter, err := regexp.Compile(scope.instrumentationFilter)
	if err != nil {
		return false
	}
	dir := path.Dir(file)
	if dir == "." {
		dir = ""
	}
	stem := strings.TrimSuffix(path.Base(file), path.Ext(file))
	for _, label := range []string{"//" + dir, "//" + dir + ":" + path.Base(dir), "//" + dir + ":" + stem} {
		if filter.MatchString(label) {
			return true
		}
	}
	return false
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
