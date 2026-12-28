package collector_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	parsefind "github.com/usegavel/gavel/core/casefile/application/parsefindings"
	"github.com/usegavel/gavel/core/casefile/infrastructure/bazel/collector"
	"github.com/usegavel/gavel/core/casefile/infrastructure/sarif"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

const golangciDoc = `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"golangci-lint"}},"results":[
{"ruleId":"errcheck","message":{"text":"unchecked"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"app/a.go"},"region":{"startLine":3}}}]}]}]}`

const crashedBridgeDoc = `{"runs":[{"tool":{"driver":{"name":"crash"}},"results":[],"invocations":[{"executionSuccessful":false,"toolExecutionNotifications":[{"message":{"text":"tool crashed on a.sh"}}]}]}]}`

const brokenBridgeDoc = `{"runs":[{"tool":{"driver":{"name":"contract"}},"results":[{"ruleId":"","message":{"text":"m"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"a.sh"},"region":{"startLine":1}}}]}]}]}`

type flowRunner struct {
	analysis *runner.AnalysisResult
	bridges  map[string]*runner.BridgeResult
	errs     map[string]error
}

func (f *flowRunner) RunAnalysis(_ context.Context, _ runner.AnalysisConfig) (*runner.AnalysisResult, error) {
	return f.analysis, nil
}

func (f *flowRunner) RunBridge(_ context.Context, config runner.BridgeConfig) (*runner.BridgeResult, error) {
	if err := f.errs[config.Aspect]; err != nil {
		return nil, err
	}
	return f.bridges[config.Aspect], nil
}

func bridgeNamed(name string) collectevidence.BridgeSpec {
	return collectevidence.BridgeSpec{Name: name, Aspect: "//tools:" + name, SARIFSuffix: "." + name + ".sarif"}
}

func bridgeFiles(docs ...string) *runner.BridgeResult {
	result := &runner.BridgeResult{}
	for index, doc := range docs {
		result.Files = append(result.Files, runner.SARIFFile{Name: fmt.Sprintf("app/x%d.sarif", index), Data: []byte(doc)})
	}
	return result
}

func summaryOf(result collectevidence.Result) []string {
	lines := make([]string, 0, len(result.Evidences)+len(result.RawSARIF)+1)
	for _, ev := range result.Evidences {
		line := fmt.Sprintf("evidence %s source=%s findings=%d", ev.Subtype, ev.Source, len(ev.Findings))
		if ev.ToolExecution != nil {
			for _, failure := range ev.ToolExecution.Failures {
				line += fmt.Sprintf(" failure[%s|%s|degraded=%t|%s]", failure.Tool, failure.Reason, failure.Degraded, failure.Provenance)
			}
		}
		lines = append(lines, line)
	}
	for _, raw := range result.RawSARIF {
		lines = append(lines, fmt.Sprintf("raw %s source=%s provenance=%q bytes=%d", raw.Format, raw.Source, raw.Provenance, len(raw.Data)))
	}
	lines = append(lines, fmt.Sprintf("findings=%d docs=%d buildWarning=%q unanalyzed=%v", result.FindingsCount, len(result.SARIFDocs), result.BuildWarning, result.UnanalyzedTools))
	return lines
}

func executeFlow(t *testing.T, fake *flowRunner, bridges ...collectevidence.BridgeSpec) collectevidence.Result {
	t.Helper()
	parser := sarif.NewParser()
	findingsHandler := parsefind.NewHandler(map[string]parsefind.Parser{"sarif": parser})
	handler := collectevidence.NewHandler(
		collector.NewBazelFindingsCollector(fake), nil, nil,
		findingsHandler, nil, nil,
		collectevidence.WithToolExecutionParser(parser),
		collectevidence.WithBridgeCollector(collector.NewBazelBridgeCollector(fake), sarif.NewBridgeSubmissions()),
	)
	cmd, err := collectevidence.NewCommand(t.TempDir(), "//app/...", "app", "main", nil, true,
		collectevidence.WithToolSelection(map[string][]string{"go": {"golangci-lint", "dddcheck"}}),
		collectevidence.WithBridges(bridges),
		collectevidence.WithBazelConfigs([]string{"ci"}))
	require.NoError(t, err)
	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	return result
}

func TestCollectEvidence_FindingsAndBridgesOverTheRealCollectors(t *testing.T) {
	fake := &flowRunner{
		analysis: &runner.AnalysisResult{
			SARIFFiles:   map[string][]runner.SARIFFile{"go_golangci_lint_submission_aspect": {{Name: "app/a.golangci.sarif", Data: []byte(golangciDoc)}}},
			BuildWarning: errors.New("bazel build had failures"),
		},
		bridges: map[string]*runner.BridgeResult{
			"//tools:todo":     bridgeFiles(validBridgeDoc, validBridgeDoc),
			"//tools:crash":    bridgeFiles(crashedBridgeDoc),
			"//tools:contract": bridgeFiles(validBridgeDoc, brokenBridgeDoc, "{nope", brokenBridgeDoc, brokenBridgeDoc),
		},
		errs: map[string]error{"//tools:nobuild": errors.New("bazel build failed: boom")},
	}

	result := executeFlow(t, fake, bridgeNamed("todo"), bridgeNamed("nobuild"), bridgeNamed("crash"), bridgeNamed("contract"))

	assert.Equal(t, []string{
		"evidence code_quality source=golangci-lint findings=1",
		"evidence code_quality source=todo findings=1",
		"evidence code_quality source=todo findings=1",
		"evidence tool_execution source=nobuild findings=0 failure[nobuild|bazel build failed: boom|degraded=false|bridge]",
		"evidence code_quality source=crash findings=0",
		"evidence tool_execution source=crash findings=0 failure[crash|tool crashed on a.sh|degraded=false|bridge]",
		"evidence tool_execution source=contract findings=0 failure[contract|SARIF contract violated in 4 of 5 files (see gavel-tools docs/bridge.md): app/x1.sarif: runs[0]: results[0]: ruleId must be non-empty; app/x2.sarif: not valid SARIF JSON: invalid character 'n' looking for beginning of object key string; app/x3.sarif: runs[0]: results[0]: ruleId must be non-empty; and 1 more|degraded=false|bridge]",
		"evidence tool_execution source=bazel findings=0 failure[dddcheck|analysed nothing in this project: check that its targets exist, or take it out of tooling|degraded=true|catalog]",
		"evidence tool_execution source=bazel findings=0 failure[bazel|some targets failed to build, so they were not analyzed|degraded=false|catalog]",
		"raw sarif source=golangci-lint.sarif provenance=\"\" bytes=239",
		"raw sarif source=todo provenance=\"bridge\" bytes=308",
		"raw sarif source=todo provenance=\"bridge\" bytes=308",
		"raw sarif source=crash provenance=\"bridge\" bytes=264",
		"findings=2 docs=4 buildWarning=\"bazel build had failures\" unanalyzed=[dddcheck]",
	}, summaryOf(result))
}

func TestCollectEvidence_AToolWhoseReportsAreAllOutOfTheScopeAnalysedNothing(t *testing.T) {
	fake := &flowRunner{
		analysis: &runner.AnalysisResult{
			SARIFFiles: map[string][]runner.SARIFFile{"go_golangci_lint_submission_aspect": {{Name: "other/a.golangci.sarif", Data: []byte(golangciDoc)}}},
		},
		bridges: map[string]*runner.BridgeResult{"//tools:todo": {Files: []runner.SARIFFile{{Name: "other/a.todo.sarif", Data: []byte(validBridgeDoc)}}}},
	}

	result := executeFlow(t, fake, bridgeNamed("todo"))

	assert.Empty(t, result.ReportedTools)
	assert.Equal(t, []string{"golangci-lint", "dddcheck"}, result.UnanalyzedTools)
	assert.Zero(t, result.FindingsCount)
	assert.Contains(t, summaryOf(result), "evidence tool_execution source=todo findings=0 failure[todo|the bridge reported only on packages outside the project or excluded from it, so it analysed nothing here|degraded=false|bridge]")
}
