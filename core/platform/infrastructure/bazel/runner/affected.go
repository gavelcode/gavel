package runner

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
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

func (r *BazelTargetResolver) FindAffectedTargets(ctx context.Context, workspace string, changedFiles []string, scope string) ([]string, string, error) {
	if len(changedFiles) == 0 {
		return nil, "", nil
	}

	fileSet := buildAffectedFileSet(workspace, changedFiles)
	if fileSet == "" {
		return nil, "the changed file names cannot be written in a Bazel query", nil
	}

	ctx, cancel := context.WithTimeout(ctx, bazelQueryTimeout)
	defer cancel()

	query, err := buildRdepsQuery(fileSet, scope)
	if err != nil {
		return nil, "", err
	}

	queryFile, cleanup, err := writeQueryFile(query)
	if err != nil {
		return nil, "", err
	}
	defer cleanup()

	stdout, stderr, err := r.runner.Run(ctx, workspace, "bazel", "query", "--query_file="+queryFile, "--output=label", "--keep_going")
	labels := parseAffectedLabels(string(stdout))
	if err != nil {
		if len(labels) > 0 {
			return labels, incompleteReason(string(stderr), err), nil
		}
		return nil, incompleteReason(string(stderr), err), fmt.Errorf("bazel query: %w\n%s", err, string(stderr))
	}

	return labels, "", nil
}

const maxReasonLines = 3

func incompleteReason(stderr string, cause error) string {
	var lines []string
	for _, line := range strings.Split(stderr, "\n") {
		if reason, ok := strings.CutPrefix(strings.TrimSpace(line), "ERROR: "); ok {
			lines = append(lines, reason)
		}
	}
	if len(lines) == 0 {
		return fmt.Sprintf("bazel could not load everything: %v", cause)
	}
	if len(lines) > maxReasonLines {
		more := len(lines) - maxReasonLines
		lines = append(lines[:maxReasonLines], fmt.Sprintf("and %d more errors", more))
	}
	return strings.Join(lines, "; ")
}

func writeQueryFile(query string) (string, func(), error) {
	workDir, err := os.MkdirTemp("", "gavel-query-")
	if err != nil {
		return "", nil, fmt.Errorf("create scratch dir: %w", err)
	}
	cleanup := func() {
		if err := os.RemoveAll(workDir); err != nil {
			fmt.Fprintf(os.Stderr, "failed to remove %s: %v\n", workDir, err)
		}
	}
	path := filepath.Join(workDir, "query.txt")
	if err := os.WriteFile(path, []byte(query), 0o600); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("write query file: %w", err)
	}
	return path, cleanup, nil
}

func buildAffectedFileSet(workspace string, changedFiles []string) string {
	labels := make([]string, 0, len(changedFiles))
	for _, f := range changedFiles {
		rel := strings.TrimPrefix(f, workspace+"/")
		if quoted, ok := quoteQueryWord(rel); ok {
			labels = append(labels, quoted)
		}
	}
	return strings.Join(labels, " ")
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

func buildRdepsQuery(fileSet, scope string) (string, error) {
	universe := "//..."
	if scope != "" {
		quoted, ok := quoteQueryWord(scope)
		if !ok {
			return "", fmt.Errorf("bazel query scope: %s contains both quote characters and cannot be written in a Bazel query", scope)
		}
		universe = quoted
	}
	return fmt.Sprintf("rdeps(%s, set(%s))", universe, fileSet), nil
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

func parseAffectedLabels(output string) []string {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	var labels []string
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line != "" && strings.HasPrefix(line, "//") {
			labels = append(labels, line)
		}
	}
	return labels
}
