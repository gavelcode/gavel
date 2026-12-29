package git

import (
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
	cmd := exec.CommandContext(ctx, "git", "rev-parse", "HEAD")
	cmd.Dir = workspace
	out, err := cmd.Output()
	if err != nil {
		return "", askFailure(ctx, "resolve commit SHA", "--commit", err)
	}
	return strings.TrimSpace(string(out)), nil
}

func (sc *SourceContext) Branch(ctx context.Context, workspace string) (string, error) {
	symbolic := exec.CommandContext(ctx, "git", "symbolic-ref", "--quiet", "HEAD")
	symbolic.Dir = workspace
	out, err := symbolic.Output()
	if err == nil {
		return strings.TrimPrefix(strings.TrimSpace(string(out)), "refs/heads/"), nil
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 {
		return "", askFailure(ctx, "resolve branch", "--branch", err)
	}
	detached := exec.CommandContext(ctx, "git", "rev-parse", "--abbrev-ref", "HEAD")
	detached.Dir = workspace
	out, err = detached.Output()
	if err != nil {
		return "", askFailure(ctx, "resolve branch", "--branch", err)
	}
	return strings.TrimSpace(string(out)), nil
}

func askFailure(ctx context.Context, action, flag string, err error) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("%s: git did not answer before the --timeout ran out: %w", action, err)
	}
	if ctx.Err() != nil {
		return fmt.Errorf("%s: interrupted: %w", action, err)
	}
	return fmt.Errorf("%s: %w (use %s to specify manually)", action, err, flag)
}
