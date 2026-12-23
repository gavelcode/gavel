package judge

import "strings"

func scopeTargetsToPattern(targets []string, pattern string, excludes []string) []string {
	var scoped []string
	for _, t := range targets {
		if matchesPattern(t, pattern) && !isExcluded(t, excludes) {
			scoped = append(scoped, t)
		}
	}
	return scoped
}

func packageOf(target string) string {
	if i := strings.LastIndex(target, ":"); i >= 0 {
		return target[:i]
	}
	return target
}

func withinPackages(pkg, pattern string) bool {
	base := strings.TrimSuffix(strings.TrimSuffix(pattern, "..."), "/")
	return pkg == base || strings.HasPrefix(pkg, base+"/")
}

func matchesPattern(target, pattern string) bool {
	if !strings.HasSuffix(pattern, "...") {
		return target == pattern
	}
	return withinPackages(packageOf(target), pattern)
}

func isExcluded(target string, excludes []string) bool {
	for _, exclude := range excludes {
		if matchesPattern(target, exclude) {
			return true
		}
	}
	return false
}
