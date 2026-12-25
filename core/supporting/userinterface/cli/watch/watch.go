package watch

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/usegavel/gavel/core/supporting/application/analyzetarget"
)

const (
	detectWorkspaceTimeout = 30 * time.Second
	detectVersionTimeout   = 5 * time.Second
)

func NewCommand(handler *analyzetarget.Handler, resolver analyzetarget.TargetResolver) *cobra.Command {
	opts := Options{}
	cmd := &cobra.Command{
		Use:   "watch",
		Short: "Watch workspace and emit JSONL analysis events",
		Long: `Watch reacts to file changes by running bazel lint aspects on affected
targets and emits one JSON event per line to stdout. Designed to be consumed
by tooling — LLM monitor modes, CI pipelines.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return Run(cmd.Context(), os.Stdout, opts, handler, resolver)
		},
	}
	RegisterFlags(cmd, &opts)
	return cmd
}

func Run(ctx context.Context, stdout io.Writer, opts Options, handler *analyzetarget.Handler, resolver analyzetarget.TargetResolver) (runErr error) {
	if opts.Workspace == "" {
		ws, err := detectWorkspace(ctx)
		if err != nil {
			return err
		}
		opts.Workspace = ws
	}
	emit := NewEmitter(stdout)

	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))

	onChange := func(ctx context.Context, files []string) error {
		if err := emit.Changed(files); err != nil {
			return err
		}
		targets, err := resolver.FindAffectedTargets(ctx, opts.Workspace, files, "")
		if err != nil {
			log.WarnContext(ctx, "find affected targets", "err", err)
			targets = nil
		}
		if len(targets) == 0 {
			return nil
		}
		if err := emit.Affected(targets); err != nil {
			return err
		}
		for _, target := range targets {
			select {
			case <-ctx.Done():
				return nil
			default:
			}
			if err := analyzeAndEmit(ctx, handler, opts.Workspace, target, opts.Languages, emit); err != nil {
				return err
			}
		}
		return nil
	}

	watcher, err := NewFileWatcher(opts.Workspace, opts.Debounce, onChange, log)
	if err != nil {
		return err
	}

	watcher.onStart = func() error {
		return emit.Started(opts.Workspace, detectBazelVersion(ctx, opts.Workspace))
	}
	defer func() {
		if err := emit.Stopped("signal"); err != nil && runErr == nil {
			runErr = err
		}
	}()
	return watcher.Run(ctx)
}

func analyzeAndEmit(ctx context.Context, handler *analyzetarget.Handler, workspace, target string, languages []string, emit *Emitter) error {
	if err := emit.AnalysisStarted(target); err != nil {
		return err
	}

	cmd, err := analyzetarget.NewCommand(workspace, target, languages)
	if err != nil {
		return emit.AnalysisFailed(target, fmt.Sprintf("invalid command: %v", err))
	}

	result, err := handler.Execute(ctx, cmd)
	if err != nil {
		return emit.AnalysisFailed(target, fmt.Sprintf("analysis failed: %v", err))
	}

	for _, f := range result.Findings {
		if err := emit.Finding(target, f.Tool, f.RuleID, f.Severity, f.FilePath, f.Line, f.Message, f.Fingerprint); err != nil {
			return err
		}
	}
	for _, failed := range result.ToolFailures {
		if err := emit.ToolFailed(target, failed.Tool, failed.Reason, failed.Degraded); err != nil {
			return err
		}
	}
	return emit.AnalysisDone(target, len(result.Findings), result.Duration)
}

func detectWorkspace(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, detectWorkspaceTimeout)
	defer cancel()

	var stdout bytes.Buffer
	cmd := exec.CommandContext(ctx, "bazel", "info", "workspace")
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("detect bazel workspace: %w", err)
	}
	return strings.TrimSpace(stdout.String()), nil
}

func detectBazelVersion(ctx context.Context, workspace string) string {
	ctx, cancel := context.WithTimeout(ctx, detectVersionTimeout)
	defer cancel()

	var stdout bytes.Buffer
	cmd := exec.CommandContext(ctx, "bazel", "version")
	cmd.Dir = workspace
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return "unknown"
	}
	for _, line := range strings.Split(stdout.String(), "\n") {
		if strings.HasPrefix(line, "Build label:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "Build label:"))
		}
	}
	return "unknown"
}
