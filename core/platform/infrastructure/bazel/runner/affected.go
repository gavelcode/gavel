package runner

import (
	"context"
	"fmt"
	"strings"
	"time"
)

const bazelQueryTimeout = 2 * time.Minute

type BazelTargetResolver struct {
	runner CommandRunner
}

func NewBazelTargetResolver(cr CommandRunner) *BazelTargetResolver {
	return &BazelTargetResolver{runner: cr}
}

func quoteQueryWord(word string) (string, bool) {
	switch {
	case !strings.Contains(word, `"`):
		return `"` + word + `"`, true
	case !strings.Contains(word, "'"):
		return "'" + word + "'", true
	default:
		return "", false
	}
}

func (r *BazelTargetResolver) FindOwnerTarget(ctx context.Context, workspace, file string) (string, error) {
	word, ok := quoteQueryWord(file)
	if !ok {
		return "", fmt.Errorf("bazel query owner: %s contains both quote characters and cannot be written in a Bazel query", file)
	}

	ctx, cancel := context.WithTimeout(ctx, bazelQueryTimeout)
	defer cancel()

	stdout, stderr, err := r.runner.Run(ctx, workspace, "bazel", "query", word, "--output=package")
	if err != nil {
		return "", fmt.Errorf("bazel query owner: %w\n%s", err, string(stderr))
	}

	pkg := strings.TrimSpace(string(stdout))
	if pkg == "" {
		return "", fmt.Errorf("no package found for file %s", file)
	}
	return buildOwnerTarget(pkg), nil
}

func buildOwnerTarget(pkg string) string {
	return "//" + pkg + ":all"
}
