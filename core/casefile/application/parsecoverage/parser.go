package parsecoverage

import "context"

type Parser interface {
	Parse(ctx context.Context, data []byte) (Parsed, error)
}

type SourceCode interface {
	HoldsFile(workspace, file string) bool
	DeclaresItselfGenerated(workspace, file string) (bool, error)
	ExecutableLinesOf(workspace, file string) ([]int, error)
	TestLinesOf(workspace, file string) ([]int, error)
}
