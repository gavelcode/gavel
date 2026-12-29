package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

type SourceContext struct{}

func NewSourceContext() *SourceContext {
	return &SourceContext{}
}

func (sc *SourceContext) CommitSHA(ctx context.Context, workspace string) (string, error) {
	out, err := revParse(ctx, workspace, "HEAD")
	if err != nil {
		return "", fmt.Errorf("%w: pass --commit to say which commit this is", err)
	}
	return out, nil
}

func (sc *SourceContext) Branch(ctx context.Context, workspace string) (string, error) {
	out, err := revParse(ctx, workspace, "--abbrev-ref", "HEAD")
	if err != nil {
		return "", fmt.Errorf("%w: pass --branch to say which branch this is", err)
	}
	return out, nil
}

func revParse(ctx context.Context, workspace string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"rev-parse"}, args...)...)
	cmd.Dir = workspace
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err == nil {
		return strings.TrimSpace(string(out)), nil
	}
	message := stderr.String()
	switch {
	case errors.Is(err, exec.ErrNotFound):
		return "", errors.New("git was not found in the PATH, so the commit and the branch cannot be known")
	case strings.Contains(message, "not a git repository"):
		return "", fmt.Errorf("%s is not a git repository, so the commit and the branch cannot be known", workspace)
	case strings.Contains(message, "unknown revision") || strings.Contains(message, "ambiguous argument 'HEAD'") || strings.Contains(message, "Needed a single revision"):
		return "", fmt.Errorf("the git repository of %s has no commits yet, so the commit and the branch cannot be known", workspace)
	}
	return "", fmt.Errorf("git could not tell the commit or the branch of %s (%s): %w", workspace, strings.TrimSpace(message), err)
}
