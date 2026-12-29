package executor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const defaultTimeout = 30 * time.Minute

type Outcome struct {
	Stdout   string
	Stderr   string
	ExitCode int
}

func (o Outcome) Said() string {
	if said := strings.TrimSpace(o.Stderr); said != "" {
		return said
	}
	return strings.TrimSpace(o.Stdout)
}

type CLI struct {
	binaryPath string
	workspace  string
	timeout    time.Duration
}

func New(workspace string) *CLI {
	binary, err := os.Executable()
	if err != nil {
		binary = "gavel"
	}
	return &CLI{
		binaryPath: binary,
		workspace:  workspace,
		timeout:    defaultTimeout,
	}
}

func NewWithBinary(binaryPath, workspace string) *CLI {
	return &CLI{
		binaryPath: binaryPath,
		workspace:  workspace,
		timeout:    defaultTimeout,
	}
}

func (c *CLI) WithTimeout(timeout time.Duration) *CLI {
	copied := *c
	copied.timeout = timeout
	return &copied
}

func (c *CLI) Run(ctx context.Context, args ...string) (Outcome, error) {
	return c.run(ctx, c.workspace, args...)
}

func (c *CLI) RunJSON(ctx context.Context, args ...string) (Outcome, error) {
	return c.runJSON(ctx, c.workspace, args...)
}

func (c *CLI) RunIn(ctx context.Context, gavelspace string, args ...string) (Outcome, error) {
	return c.run(ctx, c.dir(gavelspace), args...)
}

func (c *CLI) RunInJSON(ctx context.Context, gavelspace string, args ...string) (Outcome, error) {
	return c.runJSON(ctx, c.dir(gavelspace), args...)
}

func (c *CLI) Workspace(gavelspace string) string {
	return c.dir(gavelspace)
}

func (c *CLI) dir(gavelspace string) string {
	if gavelspace == "" {
		return c.workspace
	}
	return gavelspace
}

func (c *CLI) RunDocument(ctx context.Context, args ...string) (Outcome, error) {
	out, err := c.run(ctx, c.workspace, args...)
	if err != nil {
		return out, err
	}
	return out, c.requireDocument(out)
}

func (c *CLI) runJSON(ctx context.Context, dir string, args ...string) (Outcome, error) {
	out, err := c.run(ctx, dir, append(args, "--json")...)
	if err != nil {
		return out, err
	}
	return out, c.requireDocument(out)
}

func (c *CLI) requireDocument(out Outcome) error {
	if json.Valid([]byte(out.Stdout)) {
		return nil
	}
	if said := out.Said(); said != "" {
		return errors.New(said)
	}
	return fmt.Errorf("%s printed no JSON document and no error (exit status %d)", c.name(), out.ExitCode)
}

func (c *CLI) name() string {
	return filepath.Base(c.binaryPath)
}

func (c *CLI) run(ctx context.Context, dir string, args ...string) (Outcome, error) {
	runCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	if dir == "" {
		dir = os.Getenv("BUILD_WORKSPACE_DIRECTORY")
	}

	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(runCtx, c.binaryPath, args...)
	if dir != "" {
		cmd.Dir = dir
		cmd.Env = withoutWorkspaceVariable(os.Environ())
	}
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	out := Outcome{Stdout: stdout.String(), Stderr: stderr.String()}
	if err == nil {
		return out, nil
	}
	if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
		return out, fmt.Errorf("%s did not finish in %s and was stopped%s", c.name(), c.timeout, afterStderr(out))
	}
	if ctx.Err() != nil {
		return out, fmt.Errorf("%s was cancelled before it finished%s", c.name(), afterStderr(out))
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return out, fmt.Errorf("%s could not start: %w", c.name(), err)
	}
	if !exitErr.Exited() {
		return out, fmt.Errorf("%s was killed (%s) before it finished%s", c.name(), exitErr.String(), afterStderr(out))
	}
	out.ExitCode = exitErr.ExitCode()
	return out, nil
}

func afterStderr(out Outcome) string {
	if said := strings.TrimSpace(out.Stderr); said != "" {
		return ": " + said
	}
	return ""
}

func withoutWorkspaceVariable(environment []string) []string {
	kept := make([]string, 0, len(environment))
	for _, entry := range environment {
		if strings.HasPrefix(entry, "BUILD_WORKSPACE_DIRECTORY=") {
			continue
		}
		kept = append(kept, entry)
	}
	return kept
}
