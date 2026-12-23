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
	seen := make(map[string]bool)
	for _, test := range tests {
		path, err := localPath(test.uri)
		if err != nil {
			if testlogs == "" {
				testlogs, err = resolveTestlogsDirWith(ctx, cmd, workspace)
				if err != nil {
					return nil, 0, fmt.Errorf("resolve testlogs dir: %w", err)
				}
			}
			path, err = testlogCoveragePath(testlogs, test)
			if err != nil {
				missing = append(missing, test.label)
				continue
			}
		}
		if seen[path] {
			continue
		}
		seen[path] = true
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
		return nil, 0, fmt.Errorf("coverage of %d of %d tests is not available on disk, so coverage was not measured completely: %s", len(missing), len(tests), strings.Join(missing, ", "))
	}
	if count == 0 {
		return nil, 0, nil
	}
	return merged.Bytes(), count, nil
}

func testlogCoveragePath(testlogsDir string, test reportedTest) (string, error) {
	label := test.label
	switch {
	case strings.HasPrefix(label, "@@//"):
		label = label[len("@@"):]
	case strings.HasPrefix(label, "@//"):
		label = label[len("@"):]
	}
	pkg, name, found := strings.Cut(label, ":")
	if !strings.HasPrefix(pkg, "//") || !found || name == "" || strings.Contains(label, "..") {
		return "", fmt.Errorf("label %q is not a test of the main repository", test.label)
	}
	dir := filepath.Join(testlogsDir, filepath.FromSlash(strings.TrimPrefix(pkg, "//")), filepath.FromSlash(name))
	return filepath.Join(dir, runShardFolder(test), "coverage.dat"), nil
}

func runShardFolder(test reportedTest) string {
	var folder string
	if test.shards > 1 {
		folder = fmt.Sprintf("shard_%d_of_%d", test.shard, test.shards)
	}
	if test.runs > 1 {
		if folder != "" {
			folder += "_"
		}
		folder += fmt.Sprintf("run_%d_of_%d", test.run, test.runs)
	}
	return folder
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
