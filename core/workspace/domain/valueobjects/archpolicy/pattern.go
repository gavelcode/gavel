package archpolicy

import "strings"

const (
	recursiveSuffix = "..."
	wildcardSegment = "**"
	pathSeparator   = "/"
	literalsToPoint = 2
)

var javaSourceRoots = []string{"src/main/java/", "src/test/java/"}

type pattern string

func (p pattern) claims(folder string) bool {
	if matchPattern(folder, string(p)) {
		return true
	}
	javaPackage, belowRoot := packageOf(folder)
	if !belowRoot {
		return false
	}
	return matchPattern(javaPackage, patternPackage(string(p)))
}

func (p pattern) startsIn(folder string) bool {
	segments := strings.Split(string(p), pathSeparator)
	if _, hasRoot := packageOf(string(p)); hasRoot {
		return true
	}
	switch segments[0] {
	case wildcardSegment, recursiveSuffix:
		return true
	}
	if segments[0] == firstSegment(folder) {
		return true
	}
	javaPackage, belowRoot := packageOf(folder)
	if !belowRoot {
		return false
	}
	return sharesLeadingLiterals(segments, strings.Split(javaPackage, pathSeparator))
}

func sharesLeadingLiterals(segments, packageSegments []string) bool {
	literals := 0
	for _, segment := range segments {
		if segment == wildcardSegment || segment == recursiveSuffix || literals == literalsToPoint {
			break
		}
		literals++
	}
	if literals == 0 || len(packageSegments) < literals {
		return false
	}
	for index := 0; index < literals; index++ {
		if segments[index] != packageSegments[index] {
			return false
		}
	}
	return true
}

func firstSegment(folder string) string {
	first, _, _ := strings.Cut(folder, pathSeparator)
	return first
}

func patternPackage(value string) string {
	if javaPackage, hasRoot := packageOf(value); hasRoot {
		return javaPackage
	}
	return value
}

func packageOf(path string) (string, bool) {
	normalized := path + pathSeparator
	rootEnd := -1
	for _, root := range javaSourceRoots {
		if end := sourceRootEnd(normalized, root); end >= 0 && (rootEnd < 0 || end < rootEnd) {
			rootEnd = end
		}
	}
	if rootEnd < 0 {
		return "", false
	}
	return strings.TrimSuffix(normalized[rootEnd:], pathSeparator), true
}

func sourceRootEnd(path, root string) int {
	if strings.HasPrefix(path, root) {
		return len(root)
	}
	if index := strings.Index(path, pathSeparator+root); index >= 0 {
		return index + 1 + len(root)
	}
	return -1
}

func matchPattern(path, value string) bool {
	if strings.Contains(value, wildcardSegment) {
		return matchParts(strings.Split(path, pathSeparator), strings.Split(value, pathSeparator), 0, 0)
	}
	return matchSimple(path, value)
}

func matchSimple(path, value string) bool {
	if !strings.HasSuffix(value, recursiveSuffix) {
		return path == value
	}
	prefix := strings.TrimSuffix(strings.TrimSuffix(value, recursiveSuffix), pathSeparator)
	return path == prefix || strings.HasPrefix(path, prefix+pathSeparator)
}

func matchParts(pathParts, patternParts []string, patternIndex, pathIndex int) bool {
	for patternIndex < len(patternParts) && pathIndex < len(pathParts) {
		segment := patternParts[patternIndex]
		if segment == wildcardSegment {
			return matchDoubleWildcard(pathParts, patternParts, patternIndex, pathIndex)
		}
		if segment == recursiveSuffix {
			return true
		}
		if segment != pathParts[pathIndex] {
			return false
		}
		patternIndex++
		pathIndex++
	}
	if patternIndex < len(patternParts) && patternParts[patternIndex] == recursiveSuffix {
		return true
	}
	return patternIndex == len(patternParts) && pathIndex == len(pathParts)
}

func matchDoubleWildcard(pathParts, patternParts []string, patternIndex, pathIndex int) bool {
	remaining := patternParts[patternIndex+1:]
	for start := pathIndex; start < len(pathParts); start++ {
		if matchParts(pathParts, remaining, 0, start) {
			return true
		}
	}
	return false
}
