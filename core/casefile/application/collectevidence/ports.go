package collectevidence

import (
	"context"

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

type CoverageResult struct {
	Data    []byte
	Warning CoverageWarning
	Tests   TestOutcome
}

type CoverageCollector interface {
	CollectCoverage(ctx context.Context, workspace string, targets []string, languages []string, bazelConfigs []string) (CoverageResult, error)
}

type ArchitectureCollector interface {
	CollectViolations(ctx context.Context, workspace string, targets []string, selection map[string][]string, bazelConfigs []string) (*evidencedto.Evidence, [][]byte, error)
}

type ChangedLinesSource interface {
	ChangedLines(ctx context.Context, workspace, baseRef string) (map[string][]int, error)
}

type ToolExecutionParser interface {
	ParseToolExecutions(data []byte) ([]evidencedto.ToolFailure, error)
}

// BridgeSpec is a project-declared linter aspect (see project model Bridge).
type BridgeSpec struct {
	Name        string
	Aspect      string
	SARIFSuffix string
	BuildFlags  []string
}

// BridgeResult is what running a project's bridges produced. Findings and tool
// failures are already marked as bridge provenance; RawFiles are the validated
// SARIF documents (tagged for emission) and carry no failures of their own.
type BridgeResult struct {
	Evidences []evidencedto.Evidence
	RawFiles  []RawFile
}

// BridgeCollector builds and judges the project's bridges. A bridge that
// breaks the contract yields a failed tool execution, never an error.
type BridgeCollector interface {
	CollectBridges(ctx context.Context, workspace string, targets []string, bridges []BridgeSpec, bazelConfigs []string) (BridgeResult, error)
}

// CollectionPlan announces everything one Execute will ask its collectors for,
// so collectors sharing a backend can serve it from a single run.
type CollectionPlan struct {
	Workspace     string
	Targets       []string
	ToolSelection map[string][]string
	Bridges       []BridgeSpec
	BazelConfigs  []string
}

// Batcher is told about a full run before its collectors are called; the
// returned end function releases the plan once the run is over.
type Batcher interface {
	Begin(plan CollectionPlan) (end func())
}
