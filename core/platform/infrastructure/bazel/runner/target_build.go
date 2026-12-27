package runner

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/catalog"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/moduledeps"
)

const bazelBuildTimeout = 10 * time.Minute

type TargetSARIF struct {
	Tool string
	Data []byte
}

type TargetBuilder struct {
	runner CommandRunner
}

func NewTargetBuilder(cr CommandRunner) *TargetBuilder {
	return &TargetBuilder{runner: cr}
}

func (a *TargetBuilder) Build(ctx context.Context, workspace, target string, languages []string) ([]TargetSARIF, error) {
	aspects := catalog.LintAspectsForLanguages(languages, moduledeps.Detect(workspace))
	bepPath, cleanup, err := newBuildEventFile("gavel-target-")
	if err != nil {
		return nil, err
	}
	defer cleanup()

	if err := a.runBazelBuildTarget(ctx, workspace, target, aspects, bepPath); err != nil {
		return nil, err
	}

	reported, err := submissionFiles(bepPath)
	if err != nil {
		return nil, err
	}

	return readReported(reported, aspects)
}

func readReported(reported []reportedFile, aspects []catalog.Aspect) ([]TargetSARIF, error) {
	var files []TargetSARIF
	for _, file := range reported {
		owners := ownersOfReport(file, aspects)
		if len(owners) == 0 {
			continue
		}
		data, err := os.ReadFile(file.path)
		if err != nil {
			return nil, fmt.Errorf("read %s reported by the build: %w", file.name, err)
		}
		for _, asp := range owners {
			files = append(files, TargetSARIF{Tool: ExtractToolName(data, asp.Name), Data: data})
		}
	}
	return files, nil
}

func (a *TargetBuilder) runBazelBuildTarget(ctx context.Context, workspace, target string, aspects []catalog.Aspect, bepPath string) error {
	ctx, cancel := context.WithTimeout(ctx, bazelBuildTimeout)
	defer cancel()

	args := []string{
		"build", target,
		"--aspects=" + catalog.AspectPaths(aspects),
		"--output_groups=gavel_submissions",
		"--keep_going",
		"--build_event_json_file=" + bepPath,
		"--remote_download_toplevel",
	}

	stdout, stderr, err := a.runner.Run(ctx, workspace, "bazel", args...)
	if err != nil {
		output := string(stdout) + string(stderr)
		return fmt.Errorf("bazel %s: %w\n%s", strings.Join(args, " "), err, output)
	}
	return nil
}
