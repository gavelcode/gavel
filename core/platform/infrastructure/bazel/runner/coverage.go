package runner

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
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
		data = namedFromWorkspace(workspace, test, data)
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
	pkg, name, err := mainRepositoryLabel(test.label)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(testlogsDir, filepath.FromSlash(pkg), filepath.FromSlash(name))
	return filepath.Join(dir, runShardFolder(test), "coverage.dat"), nil
}

func mainRepositoryLabel(label string) (string, string, error) {
	canonical := label
	switch {
	case strings.HasPrefix(canonical, "@@//"):
		canonical = canonical[len("@@"):]
	case strings.HasPrefix(canonical, "@//"):
		canonical = canonical[len("@"):]
	}
	pkg, name, found := strings.Cut(canonical, ":")
	if !strings.HasPrefix(pkg, "//") || !found || name == "" || strings.Contains(canonical, "..") {
		return "", "", fmt.Errorf("label %q is not a test of the main repository", label)
	}
	return strings.TrimPrefix(pkg, "//"), name, nil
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

const (
	printedReportPrefix = "INFO: LCOV coverage report is located at "
	baselineReportName  = "_baseline_report.dat"
)

func printedReportDir(output string) (string, bool) {
	var dir string
	var found bool
	for _, line := range strings.Split(output, "\n") {
		if path, ok := strings.CutPrefix(strings.TrimSpace(line), printedReportPrefix); ok && strings.TrimSpace(path) != "" {
			dir = filepath.Dir(strings.TrimSpace(path))
			found = true
		}
	}
	return dir, found
}

func withInstrumentedFiles(ctx context.Context, log *slog.Logger, merged []byte, output string) ([]byte, error) {
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	dir, printed := printedReportDir(output)
	if !printed {
		log.WarnContext(ctx, "bazel did not say where the LCOV coverage report is: files that no test touches are not in the coverage")
		return merged, nil
	}
	path := filepath.Join(dir, baselineReportName)
	listed, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read the report of every instrumented file %s: %w", path, err)
	}
	if len(listed) == 0 {
		return merged, nil
	}
	var all bytes.Buffer
	all.Write(merged)
	all.Write(listed)
	if listed[len(listed)-1] != '\n' {
		all.WriteByte('\n')
	}
	return all.Bytes(), nil
}
