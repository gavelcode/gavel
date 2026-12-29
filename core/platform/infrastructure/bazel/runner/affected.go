package runner

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/catalog"
)

type Bazel struct {
	runner CommandRunner
	log    *slog.Logger
}

func NewBazel(commandRunner CommandRunner, log *slog.Logger) *Bazel {
	if commandRunner == nil {
		panic("runner: command runner must not be nil")
	}
	if log == nil {
		panic("runner: logger must not be nil")
	}
	return &Bazel{runner: commandRunner, log: log}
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

func (b *Bazel) FindOwnerTarget(ctx context.Context, workspace, file string) (string, error) {
	word, ok := quoteQueryWord(file)
	if !ok {
		return "", fmt.Errorf("bazel query owner: %s contains both quote characters and cannot be written in a Bazel query", file)
	}

	queryArgs := withPlainText("query", word, "--output=package")
	stdout, stderr, err := b.runner.Run(ctx, workspace, "bazel", queryArgs...)
	if err != nil {
		if ctx.Err() != nil {
			return "", runFailure(ctx, AnalysisConfig{}, queryArgs, err, string(stderr), buildFailures{})
		}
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

func (b *Bazel) ReadsFile(ctx context.Context, workspace, ownerTarget, file string, selection map[string][]string, bridged bool) (bool, error) {
	if bridged {
		return true, nil
	}
	attributes := catalog.AttributesReading(selection, file)
	if len(attributes) == 0 {
		return false, nil
	}
	pkg := strings.TrimSuffix(strings.TrimPrefix(ownerTarget, "//"), ":all")
	relative := strings.TrimPrefix(strings.TrimPrefix(file, pkg), "/")
	owner, okOwner := quoteQueryWord(ownerTarget)
	label, okLabel := quoteQueryWord("//" + pkg + ":" + relative)
	if !okOwner || !okLabel {
		return false, fmt.Errorf("bazel query srcs: %s contains both quote characters and cannot be written in a Bazel query", file)
	}

	queryArgs := withPlainText("query", fmt.Sprintf("%s intersect %s", listedIn(attributes, owner), label), "--output=label")
	stdout, stderr, err := b.runner.Run(ctx, workspace, "bazel", queryArgs...)
	if err != nil {
		if ctx.Err() != nil {
			return false, runFailure(ctx, AnalysisConfig{}, queryArgs, err, string(stderr), buildFailures{})
		}
		return false, fmt.Errorf("bazel query %s of %s: %w\n%s", strings.Join(attributes, ", "), file, err, string(stderr))
	}
	return strings.TrimSpace(string(stdout)) != "", nil
}

func listedIn(attributes []string, owner string) string {
	listed := make([]string, 0, len(attributes))
	for _, attribute := range attributes {
		listed = append(listed, fmt.Sprintf("labels(%s, %s)", attribute, owner))
	}
	if len(listed) == 1 {
		return listed[0]
	}
	return "(" + strings.Join(listed, " union ") + ")"
}

func (b *Bazel) removeScratch(ctx context.Context, buildEventFile string) {
	folder := filepath.Dir(buildEventFile)
	if err := os.RemoveAll(folder); err != nil {
		b.log.WarnContext(ctx, "could not remove the scratch folder of a bazel run", "folder", folder, "error", err)
	}
}
