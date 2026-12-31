package collectevidence

import (
	"context"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
)

type FindingsReport struct {
	Source string
	Data   []byte
	Labels []string
}

type FindingsRun struct {
	Reports      []FindingsReport
	BuildWarning string
	Unreported   []string
}

type FindingsCollector interface {
	CollectFindings(ctx context.Context, workspace string, targets []string, selection map[string][]string, bazelConfigs []string) (FindingsRun, error)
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

type CoverageResult struct {
	Data    []byte
	Warning CoverageWarning
	Reason  string
	Tests   TestOutcome

	FailedTests  []string
	BuildWarning string
}

type CoverageOptions struct {
	TestSizeFilters       string
	TestTagFilters        string
	InstrumentationFilter string
}

type CoverageCollector interface {
	CollectCoverage(ctx context.Context, workspace string, targets []string, bazelConfigs []string, options CoverageOptions) (CoverageResult, error)
}

type ArchitectureRun struct {
	SARIFDocs                [][]byte
	BuildWarning             string
	Unreported               []string
	LayerDependencies        []evidencedto.LayerDependency
	WithoutLayerDependencies []string
	Packages                 map[string][]string
}

type ArchitectureCollector interface {
	CollectViolations(ctx context.Context, workspace string, targets []string, selection map[string][]string, bazelConfigs []string) ([]evidencedto.Evidence, ArchitectureRun, error)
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

type BridgeFile struct {
	Name    string
	Data    []byte
	Package string
}

type BridgeResult struct {
	Evidences []evidencedto.Evidence
	RawFiles  []RawFile
	Packages  map[string][]string
}

type BridgeRun struct {
	Files       []BridgeFile
	NothingHere string
}

type BridgeCollector interface {
	CollectBridge(ctx context.Context, workspace string, targets []string, bridge BridgeSpec, bazelConfigs []string) (BridgeRun, error)
}

type BridgeSubmissions interface {
	ContractProblems(data []byte) []string
	MarkAsBridge(data []byte, bridge string) ([]byte, error)
	ToolFailures(data []byte) ([]evidencedto.ToolFailure, error)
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
