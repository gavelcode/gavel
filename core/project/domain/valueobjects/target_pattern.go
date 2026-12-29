package valueobjects

import (
	"fmt"
	"strings"
)

const namePunctuation = "!#$%&()+-.;<=>?@[]^_{|}~"

type patternKind int

const (
	kindRecursive patternKind = iota
	kindAllTargets
	kindTarget
)

type TargetPattern struct {
	value string
}

func NewTargetPattern(value string) (TargetPattern, error) {
	if !isTargetPattern(value) {
		return TargetPattern{}, fmt.Errorf("%w: target_pattern must be a valid Bazel pattern (e.g. //pkg/...)", ErrInvalidProject)
	}
	return TargetPattern{value: value}, nil
}

func isTargetPattern(value string) bool {
	body, ok := strings.CutPrefix(value, "//")
	if !ok || body == "" {
		return false
	}
	if body == "..." {
		return true
	}
	if directory, recursive := strings.CutSuffix(body, "/..."); recursive {
		return directory != "" && validElements(directory, true)
	}
	if strings.HasSuffix(body, "...") {
		return false
	}
	directory, name, hasName := strings.Cut(body, ":")
	if !hasName {
		return directory != "" && validElements(directory, true)
	}
	return (directory == "" || validElements(directory, true)) && validElements(name, false)
}

func validElements(text string, inPackage bool) bool {
	for index, element := range strings.Split(text, "/") {
		if element == "" || strings.Trim(element, ".") == "" {
			return false
		}
		if inPackage && index == 0 && element[0] == '-' {
			return false
		}
		for _, character := range element {
			if !isNameCharacter(character) {
				return false
			}
		}
	}
	return true
}

func isNameCharacter(character rune) bool {
	switch {
	case character >= 'a' && character <= 'z', character >= 'A' && character <= 'Z', character >= '0' && character <= '9':
		return true
	}
	return strings.ContainsRune(namePunctuation, character)
}

func WholeRepository() TargetPattern { return TargetPattern{value: "//..."} }

func (pattern TargetPattern) String() string { return pattern.value }

func (pattern TargetPattern) IsZero() bool { return pattern.value == "" }

func (pattern TargetPattern) Equal(other TargetPattern) bool { return pattern.value == other.value }

func (pattern TargetPattern) Directory() string {
	directory, _, _ := pattern.parts()
	return directory
}

func (pattern TargetPattern) IsRecursive() bool {
	_, kind, _ := pattern.parts()
	return !pattern.IsZero() && kind == kindRecursive
}

func (pattern TargetPattern) SingleTarget() (string, bool) {
	_, kind, name := pattern.parts()
	return name, !pattern.IsZero() && kind == kindTarget
}

func (pattern TargetPattern) CoversTarget(label string) bool {
	if pattern.IsZero() {
		return false
	}
	directory, name, ok := splitLabel(label)
	if !ok {
		return false
	}
	own, kind, ownName := pattern.parts()
	switch kind {
	case kindRecursive:
		return isWithin(directory, own)
	case kindAllTargets:
		return directory == own
	default:
		return directory == own && name == ownName
	}
}

func (pattern TargetPattern) TouchesPackage(directory string) bool {
	if pattern.IsZero() {
		return false
	}
	own, kind, _ := pattern.parts()
	if kind == kindRecursive {
		return isWithin(directory, own)
	}
	return directory == own
}

func (pattern TargetPattern) CoversPackage(directory string) bool {
	if pattern.IsZero() {
		return false
	}
	own, kind, _ := pattern.parts()
	switch kind {
	case kindRecursive:
		return isWithin(directory, own)
	case kindAllTargets:
		return directory == own
	default:
		return false
	}
}

func (pattern TargetPattern) Contains(other TargetPattern) bool {
	if pattern.IsZero() || other.IsZero() {
		return false
	}
	own, kind, ownName := pattern.parts()
	otherDirectory, otherKind, otherName := other.parts()
	switch kind {
	case kindRecursive:
		return isWithin(otherDirectory, own)
	case kindAllTargets:
		return otherDirectory == own && otherKind != kindRecursive
	default:
		return otherKind == kindTarget && otherDirectory == own && otherName == ownName
	}
}

func (pattern TargetPattern) parts() (string, patternKind, string) {
	body := strings.TrimPrefix(pattern.value, "//")
	if body == "..." {
		return "", kindRecursive, ""
	}
	if directory, ok := strings.CutSuffix(body, "/..."); ok {
		return directory, kindRecursive, ""
	}
	directory, name, hasName := strings.Cut(body, ":")
	if hasName && (name == "all" || name == "all-targets") {
		return directory, kindAllTargets, ""
	}
	if !hasName {
		name = lastElement(directory)
	}
	return directory, kindTarget, name
}

func splitLabel(label string) (string, string, bool) {
	body, ok := strings.CutPrefix(label, "//")
	if !ok || body == "" {
		return "", "", false
	}
	directory, name, hasName := strings.Cut(body, ":")
	if !hasName {
		name = lastElement(directory)
	}
	if name == "" {
		return "", "", false
	}
	return directory, name, true
}

func lastElement(directory string) string {
	if index := strings.LastIndex(directory, "/"); index >= 0 {
		return directory[index+1:]
	}
	return directory
}

func isWithin(directory, base string) bool {
	return base == "" || directory == base || strings.HasPrefix(directory, base+"/")
}
