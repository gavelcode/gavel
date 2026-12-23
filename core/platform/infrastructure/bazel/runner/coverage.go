package runner

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func bazelOutputPathWith(ctx context.Context, cmd CommandRunner, workspace string) (string, error) {
	stdout, stderr, err := cmd.Run(ctx, workspace, "bazel", "info", "output_path")
	if err != nil {
		return "", fmt.Errorf("bazel info output_path: %w\n%s", err, string(stderr))
	}
	return strings.TrimSpace(string(stdout)), nil
}

func mergeReportedCoverage(ctx context.Context, cmd CommandRunner, workspace string, tests []reportedTest) ([]byte, int, error) {
	var merged bytes.Buffer
	var count int
	var testlogs string
	var missing []string
	for _, test := range tests {
		path, err := localPath(test.uri)
		if err != nil {
			if testlogs == "" {
				testlogs, err = resolveTestlogsDirWith(ctx, cmd, workspace)
				if err != nil {
					return nil, 0, fmt.Errorf("resolve testlogs dir: %w", err)
				}
			}
			path, err = testlogCoveragePath(testlogs, test.label)
			if err != nil {
				return nil, 0, err
			}
		}
		data, err := os.ReadFile(path)
		if err != nil {
			missing = append(missing, test.label)
			continue
		}
		if len(data) == 0 {
			continue
		}
		merged.Write(data)
		if data[len(data)-1] != '\n' {
			merged.WriteByte('\n')
		}
		count++
	}
	if len(missing) > 0 {
		return nil, 0, fmt.Errorf("coverage of %d of %d tests is not on disk, so coverage was not measured completely: %s", len(missing), len(tests), strings.Join(missing, ", "))
	}
	if count == 0 {
		return nil, 0, nil
	}
	return merged.Bytes(), count, nil
}

func testlogCoveragePath(testlogsDir, label string) (string, error) {
	pkg, name, found := strings.Cut(strings.TrimPrefix(label, "@"), ":")
	pkg = strings.TrimPrefix(pkg, "//")
	if !found || name == "" || strings.Contains(label, "..") {
		return "", fmt.Errorf("build reported a test with an unusable label %q", label)
	}
	return filepath.Join(testlogsDir, filepath.FromSlash(pkg), filepath.FromSlash(name), "coverage.dat"), nil
}

func resolveTestlogsDirWith(ctx context.Context, cmd CommandRunner, workspace string) (string, error) {
	symlink := filepath.Join(workspace, "bazel-testlogs")
	if info, err := os.Stat(symlink); err == nil && info.IsDir() {
		return symlink, nil
	}
	outputPath, err := bazelOutputPathWith(ctx, cmd, workspace)
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(outputPath), "testlogs"), nil
}
