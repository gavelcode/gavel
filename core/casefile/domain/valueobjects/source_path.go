package valueobjects

import (
	"fmt"
	"path"
	"strings"
	"unicode"
)

const maxSourcePathBytes = 1024

type SourcePath struct {
	value string
}

func NewSourcePath(raw string) (SourcePath, error) {
	if strings.TrimSpace(raw) == "" {
		return SourcePath{}, fmt.Errorf("%w: the path must not be empty", ErrInvalidSourcePath)
	}
	for _, character := range raw {
		if !unicode.IsGraphic(character) {
			return SourcePath{}, fmt.Errorf("%w: %q has a character that is not printable", ErrInvalidSourcePath, raw)
		}
	}
	clean := path.Clean(raw)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "/") || strings.HasPrefix(clean, "../") {
		return SourcePath{}, fmt.Errorf("%w: %q is not a file inside the repository", ErrInvalidSourcePath, raw)
	}
	if len(clean) > maxSourcePathBytes {
		return SourcePath{}, fmt.Errorf("%w: a path may have at most %d bytes", ErrInvalidSourcePath, maxSourcePathBytes)
	}
	return SourcePath{value: clean}, nil
}

func (p SourcePath) String() string { return p.value }

func (p SourcePath) IsZero() bool { return p.value == "" }

func (p SourcePath) Equal(other SourcePath) bool { return p.value == other.value }
