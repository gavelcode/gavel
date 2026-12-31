package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

const shortestStatusEntry = 4

type WithoutGitError struct{ What string }

func (e WithoutGitError) Error() string {
	return e.What + ", so what changed in the workspace since the commit cannot be known"
}

func (WithoutGitError) WithoutGit() bool { return true }

func (sc *SourceContext) Changes(ctx context.Context, workspace string) ([]string, []string, error) {
	prefix, err := gitOutput(ctx, workspace, "rev-parse", "--show-prefix")
	if err != nil {
		return nil, nil, changesFailure(ctx, workspace, err)
	}
	status, err := gitOutput(ctx, workspace, "--no-optional-locks", "status", "--porcelain=v1", "-z", "--untracked-files=all", "--", ".")
	if err != nil {
		return nil, nil, changesFailure(ctx, workspace, err)
	}
	tracked, untracked := parseStatus(status, strings.TrimSuffix(prefix, "\n"))
	return tracked, untracked, nil
}

func parseStatus(status, prefix string) ([]string, []string) {
	var tracked, untracked []string
	fields := strings.Split(status, "\x00")
	for position := 0; position < len(fields); position++ {
		entry := fields[position]
		if len(entry) < shortestStatusEntry {
			continue
		}
		code, path := entry[:2], entry[3:]
		paths := []string{path}
		if strings.ContainsAny(code, "RC") && position+1 < len(fields) {
			position++
			paths = append(paths, fields[position])
		}
		for _, each := range paths {
			relative, inside := strings.CutPrefix(each, prefix)
			if !inside {
				continue
			}
			if code == "??" {
				untracked = append(untracked, relative)
				continue
			}
			tracked = append(tracked, relative)
		}
	}
	return tracked, untracked
}

func gitOutput(ctx context.Context, workspace string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = workspace
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", gitFailedError{cause: err, message: strings.TrimSpace(stderr.String())}
	}
	return string(out), nil
}

type gitFailedError struct {
	cause   error
	message string
}

func (f gitFailedError) Error() string { return f.cause.Error() + ": " + f.message }

func (f gitFailedError) Unwrap() error { return f.cause }

func changesFailure(ctx context.Context, workspace string, err error) error {
	var failed gitFailedError
	message := ""
	if errors.As(err, &failed) {
		message = failed.message
	}
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return fmt.Errorf("the time allowed for the run (--timeout) ran out while git was asked what changed in %s: %w", workspace, errors.Join(ctx.Err(), err))
	case ctx.Err() != nil:
		return fmt.Errorf("interrupted while git was asked what changed in %s: %w", workspace, errors.Join(ctx.Err(), err))
	case errors.Is(err, exec.ErrNotFound):
		return WithoutGitError{What: "git was not found in the PATH"}
	case strings.Contains(message, "not a git repository"):
		return WithoutGitError{What: workspace + " is not a git repository"}
	}
	return fmt.Errorf("git could not tell what changed in %s since the commit (%s): %w", workspace, message, err)
}
