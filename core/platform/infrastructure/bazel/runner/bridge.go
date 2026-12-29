package runner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
)

const failureOutputTailLines = 15

type BridgeConfig struct {
	Workspace    string
	Targets      []string
	Aspect       string
	SARIFSuffix  string
	BuildFlags   []string
	BazelConfigs []string
	Log          *slog.Logger
}

type SARIFFile struct {
	Name string
	Data []byte
}

type BridgeResult struct {
	Files []SARIFFile
}

func (b *Bazel) RunBridge(ctx context.Context, config BridgeConfig) (_ *BridgeResult, err error) {
	cmd := b.runner
	bepPath, cleanup, err := newBuildEventFile("gavel-bridge-")
	if err != nil {
		return nil, err
	}
	defer func() {
		if cleanupErr := cleanup(); cleanupErr != nil {
			err = errors.Join(err, cleanupErr)
		}
	}()

	args := buildBridgeArgs(config, bepPath)
	_, stderr, runErr := cmd.Run(ctx, config.Workspace, "bazel", args...)
	if runErr != nil {
		if config.Log != nil {
			config.Log.DebugContext(ctx, "bazel output of the bridge that did not build", "aspect", config.Aspect, "output", tailLines(string(stderr), failureOutputTailLines))
		}
		return nil, fmt.Errorf("bazel build failed (%w): %s", runErr, firstErrorLineOf(string(stderr)))
	}

	reported, err := submissionFiles(bepPath)
	if err != nil {
		return nil, err
	}
	var result BridgeResult
	for _, file := range reported {
		if !file.belongsTo(aspectNameOf(config.Aspect), config.SARIFSuffix) {
			continue
		}
		data, readErr := os.ReadFile(file.path)
		if readErr != nil {
			return nil, fmt.Errorf("read %s reported by the build: %w", file.name, readErr)
		}
		result.Files = append(result.Files, SARIFFile{Name: file.name, Data: data})
	}
	if len(result.Files) == 0 {
		return nil, NoBridgeSubmissionsError(config.SARIFSuffix)
	}
	return &result, nil
}

type noBridgeSubmissionsError struct{ suffix string }

func (e noBridgeSubmissionsError) Error() string {
	return fmt.Sprintf("the build produced no SARIF files ending in %q in output group %s; the aspect must emit one per analyzed target (even when it has no findings)", e.suffix, submissionsOutputGroup)
}

func NoBridgeSubmissionsError(suffix string) error {
	return noBridgeSubmissionsError{suffix: suffix}
}

func IsNoBridgeSubmissions(err error) bool {
	var missing noBridgeSubmissionsError
	return errors.As(err, &missing)
}

func buildBridgeArgs(config BridgeConfig, bepPath string) []string {
	configArgs := bazelConfigArgs(config.BazelConfigs)
	aspectArgs := []string{
		"--aspects=" + config.Aspect,
		"--output_groups=" + submissionsOutputGroup,
		"--keep_going",
		"--build_event_json_file=" + bepPath,
		"--remote_download_toplevel",
	}
	args := make([]string, 0, 1+len(configArgs)+len(plainText)+len(aspectArgs)+len(config.BuildFlags)+1+len(config.Targets))
	args = append(args, "build")
	args = append(args, configArgs...)
	args = append(args, plainText...)
	args = append(args, aspectArgs...)
	args = append(args, config.BuildFlags...)
	args = append(args, "--")
	args = append(args, config.Targets...)
	return args
}

func tailLines(text string, count int) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) > count {
		lines = lines[len(lines)-count:]
	}
	return strings.Join(lines, "\n")
}

func firstErrorLineOf(output string) string {
	lines := strings.Split(strings.TrimRight(output, "\n"), "\n")
	for _, line := range lines {
		if reason, isError := strings.CutPrefix(strings.TrimSpace(line), "ERROR: "); isError && reason != "" {
			return reason
		}
	}
	if last := strings.TrimSpace(lines[len(lines)-1]); last != "" {
		return last
	}
	return "bazel said nothing"
}
