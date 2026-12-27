package watch

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/usegavel/gavel/core/casefile/application/affectedtargets"
	"github.com/usegavel/gavel/core/casefile/application/analyzetarget"
)

type WorkspaceResolver func() (string, error)

type BazelVersion func(ctx context.Context, workspace string) string

type Dependencies struct {
	Analyze      *analyzetarget.Handler
	Affected     *affectedtargets.Handler
	Workspace    WorkspaceResolver
	BazelVersion BazelVersion
}

func (d Dependencies) mustBeComplete() {
	switch {
	case d.Analyze == nil:
		panic("watch: Analyze must not be nil")
	case d.Affected == nil:
		panic("watch: Affected must not be nil")
	case d.Workspace == nil:
		panic("watch: Workspace must not be nil")
	case d.BazelVersion == nil:
		panic("watch: BazelVersion must not be nil")
	}
}

func NewCommand(deps Dependencies) *cobra.Command {
	deps.mustBeComplete()
	opts := Options{}
	cmd := &cobra.Command{
		Use:   "watch",
		Short: "Watch workspace and emit JSONL analysis events",
		Long: `Watch reacts to file changes by running bazel lint aspects on affected
targets and emits one JSON event per line to stdout. Designed to be consumed
by tooling — LLM monitor modes, CI pipelines.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return Run(cmd.Context(), os.Stdout, opts, deps)
		},
	}
	RegisterFlags(cmd, &opts)
	return cmd
}

const signalReason = "signal"

func stopReason(failure error) string {
	if failure == nil {
		return signalReason
	}
	return failure.Error()
}

func Run(ctx context.Context, stdout io.Writer, opts Options, deps Dependencies) (runErr error) {
	deps.mustBeComplete()
	workspace, err := resolveWorkspace(opts.Workspace, deps.Workspace)
	if err != nil {
		return err
	}
	emit := NewEmitter(stdout)

	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))

	onChange := func(ctx context.Context, files []string) error {
		if err := emit.Changed(files); err != nil {
			return err
		}
		affected, err := findAffected(ctx, deps.Affected, workspace, files)
		select {
		case <-ctx.Done():
			return nil
		default:
		}
		if err != nil {
			log.WarnContext(ctx, "find affected targets", "err", err)
			return emit.Incomplete(files, err.Error())
		}
		if len(affected.Targets) > 0 {
			if err := emit.Affected(affected.Targets); err != nil {
				return err
			}
		}
		if affected.Cause != nil {
			log.WarnContext(ctx, "find affected targets", "err", affected.Cause)
		}
		if affected.Incomplete != "" {
			if err := emit.Incomplete(files, affected.Incomplete); err != nil {
				return err
			}
		}
		for _, target := range affected.Targets {
			select {
			case <-ctx.Done():
				return nil
			default:
			}
			if err := analyzeAndEmit(ctx, deps.Analyze, workspace, target, opts.Languages, emit); err != nil {
				return err
			}
		}
		return nil
	}

	watcher, err := NewFileWatcher(workspace, opts.Debounce, onChange, log)
	if err != nil {
		return err
	}

	watcher.onLost = func(cause error) error {
		return emit.Incomplete(nil, fmt.Sprintf("the file watcher lost events: %v", cause))
	}
	watcher.onStart = func() error {
		return emit.Started(workspace, deps.BazelVersion(ctx, workspace))
	}
	defer func() {
		if err := emit.Stopped(stopReason(runErr)); err != nil && runErr == nil {
			runErr = err
		}
	}()
	return watcher.Run(ctx)
}

func findAffected(ctx context.Context, handler *affectedtargets.Handler, workspace string, files []string) (affectedtargets.Result, error) {
	query, err := affectedtargets.NewQuery(workspace, files)
	if err != nil {
		return affectedtargets.Result{}, fmt.Errorf("ask for the affected targets: %w", err)
	}
	result, err := handler.Execute(ctx, query)
	if err != nil {
		return affectedtargets.Result{}, fmt.Errorf("find the affected targets: %w", err)
	}
	return result, nil
}

func resolveWorkspace(given string, resolve WorkspaceResolver) (string, error) {
	raw := strings.TrimSpace(given)
	if raw == "" {
		detected, err := resolve()
		if err != nil {
			return "", fmt.Errorf("resolve the workspace: %w", err)
		}
		raw = detected
	}
	absolute, err := filepath.Abs(raw)
	if err != nil {
		return "", fmt.Errorf("resolve the workspace %s: %w", raw, err)
	}
	real, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", fmt.Errorf("resolve the workspace %s: %w", raw, err)
	}
	info, err := os.Stat(real)
	if err != nil {
		return "", fmt.Errorf("resolve the workspace %s: %w", raw, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("resolve the workspace %s: not a directory", raw)
	}
	return filepath.Clean(real), nil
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
