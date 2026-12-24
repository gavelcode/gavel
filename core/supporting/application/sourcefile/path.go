package sourcefile

import (
	"fmt"
	"path/filepath"
	"strings"
)

type Path struct {
	value string
}

func NewPath(raw string) (Path, error) {
	if raw == "" {
		return Path{}, fmt.Errorf("%w: empty", ErrUnsafePath)
	}
	cleaned := filepath.ToSlash(filepath.Clean(raw))
	if strings.HasPrefix(cleaned, "/") || strings.HasPrefix(cleaned, "../") || cleaned == ".." {
		return Path{}, fmt.Errorf("%w: %s", ErrUnsafePath, raw)
	}
	return Path{value: raw}, nil
}

func (p Path) String() string { return p.value }

func (p Path) ContentType() string {
	switch strings.ToLower(filepath.Ext(p.value)) {
	case ".json":
		return "application/json; charset=utf-8"
	case ".html", ".htm":
		return "text/html; charset=utf-8"
	default:
		return "text/plain; charset=utf-8"
	}
}
