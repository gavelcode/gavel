package collectevidence

import (
	"context"
	"slices"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
)

type FindingsCollector interface {
	CollectFindings(ctx context.Context, workspace string, targets []string, selection map[string][]string, bazelConfigs []string) ([]evidencedto.Evidence, []RawFile, string, []string, error)
}

type CoverageWarning string

const (
	CoverageWarningNone        CoverageWarning = ""
	CoverageWarningTestsFailed CoverageWarning = "tests_failed"
	CoverageWarningNoTests     CoverageWarning = "no_tests"
	CoverageWarningPartial     CoverageWarning = "partial"
)

type TestOutcome string

const (
	TestsNotRun     TestOutcome = ""
	TestsPassed     TestOutcome = "passed"
	TestsFailed     TestOutcome = "failed"
	TestsIncomplete TestOutcome = "incomplete"
)

func (o TestOutcome) Worst(other TestOutcome) TestOutcome {
	if other.severity() > o.severity() {
		return other
	}
	return o
}

var testOutcomesBestFirst = []TestOutcome{TestsNotRun, TestsPassed, TestsIncomplete, TestsFailed}

func (o TestOutcome) severity() int {
	return slices.Index(testOutcomesBestFirst, o)
}

type CoverageResult struct {
	Data    []byte
	Warning CoverageWarning
	Tests   TestOutcome
}

type CoverageOptions struct {
	TestSizeFilters       string
	TestTagFilters        string
	InstrumentationFilter string
}

type CoverageCollector interface {
	CollectCoverage(ctx context.Context, workspace string, targets []string, languages []string, bazelConfigs []string, options CoverageOptions) (CoverageResult, error)
}

type ArchitectureRun struct {
	SARIFDocs    [][]byte
	BuildWarning string
}

type ArchitectureCollector interface {
	CollectViolations(ctx context.Context, workspace string, targets []string, selection map[string][]string, bazelConfigs []string) (*evidencedto.Evidence, ArchitectureRun, error)
}

type ChangedLinesSource interface {
	ChangedLines(ctx context.Context, workspace, baseRef string) (map[string][]int, error)
}

type ToolExecutionParser interface {
	ParseToolExecutions(data []byte) ([]evidencedto.ToolFailure, error)
}

type BridgeSpec struct {
	Name        string
	Aspect      string
	SARIFSuffix string
	BuildFlags  []string
}

type BridgeResult struct {
	Evidences []evidencedto.Evidence
	RawFiles  []RawFile
}

type BridgeCollector interface {
	CollectBridges(ctx context.Context, workspace string, targets []string, bridges []BridgeSpec, bazelConfigs []string) (BridgeResult, error)
}

type CollectionPlan struct {
	Workspace     string
	Targets       []string
	ToolSelection map[string][]string
	Bridges       []BridgeSpec
	BazelConfigs  []string
	Coverage      CoverageOptions
}

type Batcher interface {
	Begin(plan CollectionPlan) (end func())
}
