package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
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
}

type SARIFFile struct {
	Name string
	Data []byte
}

type BridgeResult struct {
	Files []SARIFFile
}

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
		if len(file.aspects) > 0 && !slices.Contains(file.aspects, aspectNameOf(config.Aspect)) {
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

type noBridgeSubmissions struct{ suffix string }

func (e noBridgeSubmissions) Error() string {
	return fmt.Sprintf("the build produced no SARIF files ending in %q in output group %s; the aspect must emit one per analyzed target (even when it has no findings)", e.suffix, submissionsOutputGroup)
}

func NoBridgeSubmissionsError(suffix string) error {
	return noBridgeSubmissions{suffix: suffix}
}

func IsNoBridgeSubmissions(err error) bool {
	var missing noBridgeSubmissions
	return errors.As(err, &missing)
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
