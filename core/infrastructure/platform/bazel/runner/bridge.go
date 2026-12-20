package runner

import (
	"context"
	"fmt"
	"os"
	"strings"
)

const failureOutputTailLines = 15

// BridgeConfig describes one project-declared aspect to build and collect.
type BridgeConfig struct {
	Workspace    string
	Targets      []string
	Aspect       string
	SARIFSuffix  string
	BuildFlags   []string
	BazelConfigs []string
}

// SARIFFile is one SARIF output the build reported.
type SARIFFile struct {
	// Name is the output's path relative to bazel-bin, for messages.
	Name string
	Data []byte
}

type BridgeResult struct {
	Files []SARIFFile
}

// RunBridge builds the bridge's aspect and returns the SARIF files that this
// very build reported in its gavel_submissions output group. It never globs
// bazel-bin, so a file left over from an earlier build cannot leak in. Any
// failure (build error, no matching output) is returned as an error whose
// message is meant to be shown to the user as the tool execution failure.
func RunBridge(ctx context.Context, config BridgeConfig) (*BridgeResult, error) {
	return runBridge(ctx, &ExecRunner{}, config)
}

func runBridge(ctx context.Context, cmd CommandRunner, config BridgeConfig) (*BridgeResult, error) {
	bepPath, cleanup, err := newBuildEventFile("gavel-bridge-")
	if err != nil {
		return nil, err
	}
	defer cleanup()

	args, err := buildBridgeArgs(config, bepPath)
	if err != nil {
		return nil, err
	}
	_, stderr, runErr := cmd.Run(ctx, config.Workspace, "bazel", args...)
	if runErr != nil {
		return nil, fmt.Errorf("bazel build failed (%v):\n%s", runErr, tailLines(string(stderr), failureOutputTailLines))
	}

	reported, err := submissionFiles(bepPath)
	if err != nil {
		return nil, err
	}
	var result BridgeResult
	for _, file := range reported {
		if !strings.HasSuffix(file.name, config.SARIFSuffix) {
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

func NoBridgeSubmissionsError(suffix string) error {
	return fmt.Errorf("the build produced no SARIF files ending in %q in output group %s; the aspect must emit one per analyzed target (even when it has no findings)", suffix, submissionsOutputGroup)
}

func buildBridgeArgs(config BridgeConfig, bepPath string) ([]string, error) {
	args := []string{"build"}
	configArgs, err := bazelConfigArgs(config.BazelConfigs)
	if err != nil {
		return nil, err
	}
	args = append(args, configArgs...)
	args = append(args,
		"--aspects="+config.Aspect,
		"--output_groups="+submissionsOutputGroup,
		"--keep_going",
		"--build_event_json_file="+bepPath,
		// The reported outputs are read from disk, so a remote cache must materialize them.
		"--remote_download_toplevel",
	)
	args = append(args, config.BuildFlags...)
	args = append(args, "--")
	args = append(args, config.Targets...)
	return args, nil
}

func tailLines(text string, count int) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) > count {
		lines = lines[len(lines)-count:]
	}
	return strings.Join(lines, "\n")
}
