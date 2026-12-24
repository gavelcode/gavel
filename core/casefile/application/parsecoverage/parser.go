package parsecoverage

import "context"

type Parser interface {
	Parse(ctx context.Context, data []byte) (Parsed, error)
}

type SourceCode interface {
	LanguageOf(file string) string
	CountsAsSource(workspace, file string) bool
	ExecutableLinesOf(workspace, file string) []int
}
