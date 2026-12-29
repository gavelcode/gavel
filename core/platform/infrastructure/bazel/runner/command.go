package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"syscall"
	"time"
)

const defaultGrace = 10 * time.Second

var plainText = []string{"--color=no", "--noshow_timestamps"}

func withPlainText(verb string, rest ...string) []string {
	args := append([]string{verb}, rest...)
	return append(args, plainText...)
}

type CommandRunner interface {
	Run(ctx context.Context, dir, name string, args ...string) (stdout, stderr []byte, err error)
}

type ExecRunner struct {
	grace time.Duration
	log   *slog.Logger
}

type ExecOption func(*ExecRunner)

func WithGrace(grace time.Duration) ExecOption {
	return func(r *ExecRunner) { r.grace = grace }
}

func NewExecRunner(log *slog.Logger, opts ...ExecOption) *ExecRunner {
	if log == nil {
		panic("runner: logger must not be nil")
	}
	r := &ExecRunner{grace: defaultGrace, log: log}
	for _, opt := range opts {
		opt(r)
	}
	return r
}

func (r *ExecRunner) Run(ctx context.Context, dir, name string, args ...string) ([]byte, []byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		group := -cmd.Process.Pid
		if err := syscall.Kill(group, syscall.SIGINT); err != nil {
			return fmt.Errorf("interrupt the process group: %w", err)
		}
		time.AfterFunc(r.grace, func() {
			if err := syscall.Kill(group, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
				r.log.WarnContext(ctx, "could not kill what the cut run left behind", "error", err)
			}
		})
		return nil
	}
	cmd.WaitDelay = r.grace + time.Second
	err := cmd.Run()
	return stdout.Bytes(), stderr.Bytes(), err
}
