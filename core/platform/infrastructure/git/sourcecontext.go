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
		return "", askFailure(ctx, "commit", "--commit", err)
	}
	return out, nil
}

func (sc *SourceContext) Branch(ctx context.Context, workspace string) (string, error) {
	symbolic := exec.CommandContext(ctx, "git", "symbolic-ref", "--quiet", "HEAD")
	symbolic.Dir = workspace
	if out, err := symbolic.Output(); err == nil {
		return strings.TrimPrefix(strings.TrimSpace(string(out)), "refs/heads/"), nil
	}
	out, err := revParse(ctx, workspace, "--abbrev-ref", "HEAD")
	if err != nil {
		return "", askFailure(ctx, "branch", "--branch", err)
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

func askFailure(ctx context.Context, what, flag string, err error) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("git did not say the %s before the --timeout ran out: %w", what, errors.Join(ctx.Err(), err))
	}
	if ctx.Err() != nil {
		return fmt.Errorf("interrupted while git was asked for the %s: %w", what, errors.Join(ctx.Err(), err))
	}
	return fmt.Errorf("%w: pass %s to say which %s this is", err, flag, what)
}
