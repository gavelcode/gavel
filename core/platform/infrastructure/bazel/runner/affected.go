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

type noTargetBuildsError struct{ cause error }

func (e noTargetBuildsError) Error() string       { return e.cause.Error() }
func (e noTargetBuildsError) Unwrap() error       { return e.cause }
func (e noTargetBuildsError) BuildsNothing() bool { return true }

var noTargetMessages = []string{"not declared in package", "no such package", "couldn't determine target from filename"}

func buildsNothing(stderr string) bool {
	failures := 0
	for _, line := range strings.Split(stderr, "\n") {
		if !strings.HasPrefix(line, "ERROR:") {
			continue
		}
		failures++
		if !containsAny(line, noTargetMessages) {
			return false
		}
	}
	return failures > 0
}

func containsAny(line string, messages []string) bool {
	for _, message := range messages {
		if strings.Contains(line, message) {
			return true
		}
	}
	return false
}

func (r *BazelTargetResolver) FindOwnerTarget(ctx context.Context, workspace, file string) (string, error) {
	word, ok := quoteQueryWord(file)
	if !ok {
		return "", fmt.Errorf("bazel query owner: %s contains both quote characters and cannot be written in a Bazel query", file)
	}

	ctx, cancel := context.WithTimeout(ctx, bazelQueryTimeout)
	defer cancel()

	stdout, stderr, err := r.runner.Run(ctx, workspace, "bazel", withPlainText("query", word, "--output=package")...)
	if err != nil {
		failure := fmt.Errorf("bazel query owner: %w\n%s", err, string(stderr))
		if buildsNothing(string(stderr)) {
			return "", noTargetBuildsError{cause: failure}
		}
		return "", failure
	}

	return buildOwnerTarget(strings.TrimSpace(string(stdout))), nil
}

func buildOwnerTarget(pkg string) string {
	return "//" + pkg + ":all"
}

func (r *BazelTargetResolver) ListsAsSource(ctx context.Context, workspace, ownerTarget, file string) (bool, error) {
	pkg := strings.TrimSuffix(strings.TrimPrefix(ownerTarget, "//"), ":all")
	relative := strings.TrimPrefix(strings.TrimPrefix(file, pkg), "/")
	owner, okOwner := quoteQueryWord(ownerTarget)
	label, okLabel := quoteQueryWord("//" + pkg + ":" + relative)
	if !okOwner || !okLabel {
		return false, fmt.Errorf("bazel query srcs: %s contains both quote characters and cannot be written in a Bazel query", file)
	}

	ctx, cancel := context.WithTimeout(ctx, bazelQueryTimeout)
	defer cancel()

	stdout, stderr, err := r.runner.Run(ctx, workspace, "bazel", withPlainText("query", fmt.Sprintf("labels(srcs, %s) intersect %s", owner, label), "--output=label")...)
	if err != nil {
		return false, fmt.Errorf("bazel query srcs of %s: %w\n%s", file, err, string(stderr))
	}
	return strings.TrimSpace(string(stdout)) != "", nil
}
