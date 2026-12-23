package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/catalog"
)

const defaultTestSizeFilters = "small,medium"

var (
	ErrCoverageTestsFailed = errors.New("tests failed during the coverage run")
	ErrCoverageNoTests     = errors.New("no tests found for coverage")
)

const (
	bazelExitTestsFailed  = 3
	bazelExitNoTestsFound = 4
)

const coverageRAMBudget = "memory=HOST_RAM*0.67"

const coveragePlatformSuffix = "gavel-coverage"

type AnalysisConfig struct {
	Workspace             string
	Targets               []string
	Aspects               []catalog.Aspect
	IncludeCoverage       bool
	TestSizeFilters       string
	TestTagFilters        string
	BazelConfigs          []string
	InstrumentationFilter string
}

type TestOutcome int

const (
	TestsNotRun TestOutcome = iota
	TestsPassed
	TestsFailed
	TestsIncomplete
)

type AnalysisResult struct {
	Tests           TestOutcome
	SARIFFiles      map[string][]SARIFFile
	CoverageData    []byte
	CoverageWarning error
	BuildWarning    error
}

func RunAnalysis(ctx context.Context, config AnalysisConfig) (*AnalysisResult, error) {
	return runAnalysis(ctx, &ExecRunner{}, config)
}

func runAnalysis(ctx context.Context, cmd CommandRunner, config AnalysisConfig) (*AnalysisResult, error) {
	bepPath, cleanup, err := newBuildEventFile("gavel-analysis-")
	if err != nil {
		return nil, err
	}
	defer cleanup()

	args, err := buildBazelArgs(config, bepPath)
	if err != nil {
		return nil, err
	}

	stdout, stderr, runErr := cmd.Run(ctx, config.Workspace, "bazel", args...)
	output := string(stdout) + string(stderr)

	reported, err := submissionFiles(bepPath)
	if err != nil {
		if runErr != nil {
			return nil, fmt.Errorf("analysis: bazel %s: %w\n%s", strings.Join(args, " "), runErr, output)
		}
		return nil, err
	}

	sarifFiles, err := collectReportedSARIF(reported, config)
	if err != nil {
		return nil, fmt.Errorf("collect sarif: %w", err)
	}

	result := &AnalysisResult{SARIFFiles: sarifFiles}

	if config.IncludeCoverage {
		result.CoverageData, result.CoverageWarning = collectCoverage(ctx, cmd, config, bepPath, runErr)
		result.Tests = testOutcome(runErr)
	}

	if config.IncludeCoverage && testsOnlyFailure(runErr) {
		return result, nil
	}

	if runErr != nil && len(sarifFiles) == 0 && result.CoverageData == nil {
		return nil, fmt.Errorf("analysis: bazel %s: %w\n%s", strings.Join(args, " "), runErr, output)
	}

	if runErr != nil {
		result.BuildWarning = fmt.Errorf("bazel build had failures (partial results collected): %w", runErr)
	}

	return result, nil
}

func testOutcome(runErr error) TestOutcome {
	switch {
	case runErr == nil:
		return TestsPassed
	case errors.Is(coverageFailureKind(runErr), ErrCoverageTestsFailed):
		return TestsFailed
	case errors.Is(coverageFailureKind(runErr), ErrCoverageNoTests):
		return TestsNotRun
	}
	return TestsIncomplete
}

func testsOnlyFailure(runErr error) bool {
	return coverageFailureKind(runErr) != nil
}

func coverageFailureKind(runErr error) error {
	var exit interface{ ExitCode() int }
	if runErr == nil || !errors.As(runErr, &exit) {
		return nil
	}
	switch exit.ExitCode() {
	case bazelExitTestsFailed:
		return ErrCoverageTestsFailed
	case bazelExitNoTestsFound:
		return ErrCoverageNoTests
	}
	return nil
}

func buildBazelArgs(config AnalysisConfig, bepPath string) ([]string, error) {
	var args []string
	if config.IncludeCoverage {
		args = append(args, "coverage")
	} else {
		args = append(args, "build")
	}

	configArgs, err := bazelConfigArgs(config.BazelConfigs)
	if err != nil {
		return nil, err
	}
	args = append(args, configArgs...)

	args = append(args,
		"--aspects="+catalog.AspectPaths(config.Aspects),
		"--output_groups=gavel_submissions",
		"--keep_going",
		"--build_event_json_file="+bepPath,
		"--remote_download_toplevel",
	)
	seenFlag := make(map[string]bool)
	for _, aspect := range config.Aspects {
		for _, flag := range aspect.BuildFlags {
			if !seenFlag[flag] {
				seenFlag[flag] = true
				args = append(args, flag)
			}
		}
	}

	if config.IncludeCoverage {
		sizeFilters := config.TestSizeFilters
		if sizeFilters == "" {
			sizeFilters = defaultTestSizeFilters
		}
		args = append(args,
			"--test_size_filters="+sizeFilters,
			"--local_resources="+coverageRAMBudget,
			"--platform_suffix="+coveragePlatformSuffix,
		)
		if config.InstrumentationFilter != "" {
			args = append(args, "--instrumentation_filter="+config.InstrumentationFilter)
		}
	}
	if config.TestTagFilters != "" {
		args = append(args, "--test_tag_filters="+config.TestTagFilters)
	}

	args = append(args, "--")
	args = append(args, config.Targets...)
	return args, nil
}

func bazelConfigArgs(names []string) ([]string, error) {
	args := make([]string, 0, len(names))
	for _, name := range names {
		if err := validateBazelConfigName(name); err != nil {
			return nil, err
		}
		args = append(args, "--config="+name)
	}
	return args, nil
}

func validateBazelConfigName(name string) error {
	if name == "" {
		return fmt.Errorf("bazel_config: config name must not be empty")
	}
	if strings.ContainsAny(name, " \t\n=") {
		return fmt.Errorf("bazel_config: invalid config name %q: must not contain whitespace or '='", name)
	}
	if strings.HasPrefix(name, "-") {
		return fmt.Errorf("bazel_config: invalid config name %q: must not start with '-'", name)
	}
	return nil
}

type targetScope struct {
	pkg      string
	name     string
	negative bool
}

func parseTargetScope(target string) (targetScope, bool) {
	scope := targetScope{}
	if strings.HasPrefix(target, "-") {
		scope.negative = true
		target = target[1:]
	}
	target = strings.TrimPrefix(target, "@")
	if !strings.HasPrefix(target, "//") {
		return targetScope{}, false
	}
	target = strings.TrimPrefix(target, "//")
	beforeLabel, label, hasLabel := strings.Cut(target, ":")
	recursive := strings.HasSuffix(beforeLabel, "...")
	pkg := extractPackagePath("//" + target)
	scope.pkg = pkg
	switch {
	case recursive:
	case !hasLabel:
		scope.name = path.Base(pkg)
		if pkg == "" {
			scope.name = ""
		}
	case label == "all" || label == "*" || label == "all-targets" || label == "":
	default:
		scope.name = label
	}
	return scope, true
}

func parseTargetScopes(targets []string) (include, exclude []targetScope) {
	for _, target := range targets {
		scope, ok := parseTargetScope(target)
		if !ok {
			continue
		}
		if scope.negative {
			exclude = append(exclude, scope)
		} else {
			include = append(include, scope)
		}
	}
	return include, exclude
}

func existingDirs(candidates []string) []string {
	var dirs []string
	for _, dir := range candidates {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			dirs = append(dirs, dir)
		}
	}
	return outermostDirs(dirs)
}

func outermostDirs(dirs []string) []string {
	var kept []string
	for _, dir := range dirs {
		nested := false
		for _, other := range dirs {
			if other != dir && isWithin(other, dir) {
				nested = true
				break
			}
		}
		if !nested && !slices.Contains(kept, dir) {
			kept = append(kept, dir)
		}
	}
	return kept
}

func isWithin(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func collectReportedSARIF(reported []reportedFile, config AnalysisConfig) (map[string][]SARIFFile, error) {
	include, _ := parseTargetScopes(config.Targets)
	result := make(map[string][]SARIFFile)
	for _, file := range reported {
		if !inTargetScope(file.name, include) {
			continue
		}
		owners := longestSuffixOwners(file.name, config.Aspects)
		if len(owners) == 0 {
			continue
		}
		data, err := os.ReadFile(file.path)
		if err != nil {
			return nil, fmt.Errorf("read %s reported by the build: %w", file.name, err)
		}
		for _, asp := range owners {
			result[asp.Name] = append(result[asp.Name], SARIFFile{Name: file.name, Data: data})
		}
	}
	return result, nil
}

func longestSuffixOwners(name string, aspects []catalog.Aspect) []catalog.Aspect {
	var owners []catalog.Aspect
	longest := 0
	for _, asp := range aspects {
		suffix := sarifSuffix(asp)
		if !strings.HasSuffix(name, suffix) {
			continue
		}
		switch {
		case len(suffix) > longest:
			longest = len(suffix)
			owners = []catalog.Aspect{asp}
		case len(suffix) == longest:
			owners = append(owners, asp)
		}
	}
	return owners
}

func sarifSuffix(asp catalog.Aspect) string {
	if asp.SARIFSuffix == "" {
		return ".sarif"
	}
	return asp.SARIFSuffix
}

func inTargetScope(name string, include []targetScope) bool {
	if len(include) == 0 {
		return true
	}
	for _, scope := range include {
		if scope.pkg == "" || strings.HasPrefix(name, scope.pkg+"/") {
			return true
		}
	}
	return false
}

func extractPackagePath(target string) string {
	target = strings.TrimPrefix(target, "//")
	if idx := strings.LastIndex(target, ":"); idx >= 0 {
		target = target[:idx]
	}
	target = strings.TrimSuffix(target, "...")
	target = strings.TrimSuffix(target, "/")
	return target
}

func SARIFReportsFromResult(result *AnalysisResult, aspects []catalog.Aspect) []SARIFReport {
	var reports []SARIFReport
	for _, asp := range aspects {
		files, ok := result.SARIFFiles[asp.Name]
		if !ok {
			continue
		}
		for _, file := range files {
			reports = append(reports, SARIFReport{Data: file.Data, Source: ExtractToolName(file.Data, asp.Name)})
		}
	}
	return reports
}

func ToolsWithoutSubmissions(result *AnalysisResult, aspects []catalog.Aspect) []string {
	var out []string
	for _, asp := range aspects {
		if len(result.SARIFFiles[asp.Name]) == 0 {
			out = append(out, asp.Name)
		}
	}
	return out
}

func collectCoverage(ctx context.Context, cmd CommandRunner, config AnalysisConfig, bepPath string, runErr error) ([]byte, error) {
	files, ok := reportedCoverageFiles(bepPath)
	if !ok {
		return collectCoverageDataWith(ctx, cmd, config.Workspace, config.Targets, runErr)
	}
	data, count := mergeCoverageFiles(files)
	return coverageOutcome(data, count, nil, runErr)
}

func collectCoverageDataWith(ctx context.Context, _ CommandRunner, workspace string, targets []string, runErr error) ([]byte, error) {
	data, count, err := collectIndividualCoverageFiles(ctx, workspace, targets)
	return coverageOutcome(data, count, err, runErr)
}

func coverageOutcome(data []byte, count int, err, runErr error) ([]byte, error) {
	if err != nil {
		if runErr != nil {
			return nil, fmt.Errorf("bazel coverage failed and coverage collection failed: %w", runErr)
		}
		return nil, fmt.Errorf("collect coverage: %w", err)
	}

	kind := coverageFailureKind(runErr)

	if count == 0 {
		if kind != nil {
			return nil, fmt.Errorf("%w: %w", kind, runErr)
		}
		if runErr != nil {
			return nil, fmt.Errorf("bazel coverage failed and produced no coverage files: %w", runErr)
		}
		return nil, nil
	}

	if kind != nil {
		return data, fmt.Errorf("%w (coverage partially collected): %w", kind, runErr)
	}
	if runErr != nil {
		return data, fmt.Errorf("bazel coverage had partial failures (coverage still collected): %w", runErr)
	}
	return data, nil
}
