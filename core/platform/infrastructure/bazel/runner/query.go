package runner

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

func (b *Bazel) QueryTargetsOfKind(ctx context.Context, workspace, pattern string, kinds []string) ([]string, error) {
	cmd := b.runner
	if len(kinds) == 0 || strings.TrimSpace(pattern) == "" {
		return nil, nil
	}

	expr := fmt.Sprintf(`kind("^(%s)$", %s)`, strings.Join(kinds, "|"), pattern)
	stdout, stderr, err := cmd.Run(ctx, workspace, "bazel", withPlainText("query", expr, "--output=label", "--keep_going")...)
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 3 && len(stdout) > 0 {
			return parseQueryLabels(stdout), nil
		}
		return nil, fmt.Errorf("bazel query: %w\n%s", err, string(stderr))
	}
	return parseQueryLabels(stdout), nil
}

func parseQueryLabels(out []byte) []string {
	lines := strings.Split(string(out), "\n")
	labels := make([]string, 0, len(lines))
	for _, line := range lines {
		label := strings.TrimSpace(line)
		if label == "" {
			continue
		}
		labels = append(labels, label)
	}
	return labels
}
