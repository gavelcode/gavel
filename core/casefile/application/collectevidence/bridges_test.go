package collectevidence_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/infrastructure/sarif"
)

const validBridgeDoc = `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"todo"}},"results":[
{"ruleId":"todo:found","message":{"text":"TODO"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"app/a.sh"},"region":{"startLine":2}}}]}]}]}`

const brokenContractDoc = `{"runs":[{"tool":{"driver":{"name":"todo"}},"results":[{"ruleId":"","message":{"text":"m"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"a.sh"},"region":{"startLine":1}}}]}]}]}`

type fakeBridgeCollector struct {
	files   map[string][]collectevidence.BridgeFile
	errs    map[string]error
	nothing map[string]string

	called    []string
	workspace string
	targets   []string
	specs     []collectevidence.BridgeSpec
	configs   []string
}

func (f *fakeBridgeCollector) CollectBridge(_ context.Context, workspace string, targets []string, bridge collectevidence.BridgeSpec, bazelConfigs []string) (collectevidence.BridgeRun, error) {
	f.called = append(f.called, bridge.Name)
	f.workspace, f.targets, f.configs = workspace, targets, bazelConfigs
	f.specs = append(f.specs, bridge)
	if err := f.errs[bridge.Name]; err != nil {
		return collectevidence.BridgeRun{}, err
	}
	return collectevidence.BridgeRun{Files: f.files[bridge.Name], NothingHere: f.nothing[bridge.Name]}, nil
}

type countingToolExecParser struct{ calls int }

func (p *countingToolExecParser) ParseToolExecutions(_ []byte) ([]evidencedto.ToolFailure, error) {
	p.calls++
	return nil, nil
}

func bridgeSpec() collectevidence.BridgeSpec {
	return namedBridge("todo")
}

func namedBridge(name string) collectevidence.BridgeSpec {
	return collectevidence.BridgeSpec{Name: name, Aspect: "//tools:" + name + ".bzl%" + name, SARIFSuffix: "." + name + ".sarif"}
}

func bridgeDocs(docs ...string) []collectevidence.BridgeFile {
	files := make([]collectevidence.BridgeFile, 0, len(docs))
	for index, doc := range docs {
		files = append(files, collectevidence.BridgeFile{Name: fmt.Sprintf("pkg%d/x.sarif", index), Data: []byte(doc)})
	}
	return files
}

func bridgeHandler(bridges collectevidence.BridgeCollector, opts ...collectevidence.HandlerOption) *collectevidence.Handler {
	options := append([]collectevidence.HandlerOption{collectevidence.WithBridgeCollector(bridges, sarif.NewBridgeSubmissions())}, opts...)
	return newHandlerWith(&fakeFindingsCollector{}, options...)
}

func executeBridges(t *testing.T, handler *collectevidence.Handler, specs ...collectevidence.BridgeSpec) collectevidence.Result {
	t.Helper()
	cmd, err := collectevidence.NewCommand("/ws", "//app/...", "app", "main", nil, true,
		collectevidence.WithBridges(specs),
		collectevidence.WithScopedTargets([]string{"//app:a"}),
		collectevidence.WithBazelConfigs([]string{"ci"}))
	require.NoError(t, err)
	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	return result
}

func executeWholeProject(t *testing.T, handler *collectevidence.Handler, specs ...collectevidence.BridgeSpec) collectevidence.Result {
	t.Helper()
	cmd, err := collectevidence.NewCommand("/ws", "//app/...", "app", "main", nil, true, collectevidence.WithBridges(specs))
	require.NoError(t, err)
	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	return result
}

func TestExecute_ABridgeThatHadNothingToDoInARunOverPartOfTheProjectBlamesNobody(t *testing.T) {
	bridges := &fakeBridgeCollector{nothing: map[string]string{"todo": "the bridge reported nothing in these packages"}}

	result := executeBridges(t, bridgeHandler(bridges), bridgeSpec())

	assert.Empty(t, evidencedto.ExtractToolFailures(result.Evidences))
	assert.Empty(t, result.RawSARIF)
}

func TestExecute_ABridgeThatReportedNothingInAWholeRunIsAFailureWithTheReasonItGave(t *testing.T) {
	bridges := &fakeBridgeCollector{nothing: map[string]string{"todo": "the bridge reported nothing in these packages"}}

	result := executeWholeProject(t, bridgeHandler(bridges), bridgeSpec())

	failures := evidencedto.ExtractToolFailures(result.Evidences)
	require.Len(t, failures, 1)
	assert.Equal(t, "todo", failures[0].Tool)
	assert.Equal(t, "bridge", failures[0].Provenance)
	assert.Equal(t, "the bridge reported nothing in these packages", failures[0].Reason)
}

func TestExecute_RunsEachBridgeOverTheProjectTargetsAndCountsTheirFindings(t *testing.T) {
	bridges := &fakeBridgeCollector{files: map[string][]collectevidence.BridgeFile{"todo": bridgeDocs(validBridgeDoc), "other": bridgeDocs(validBridgeDoc)}}

	result := executeBridges(t, bridgeHandler(bridges), bridgeSpec(), namedBridge("other"))

	assert.Equal(t, "/ws", bridges.workspace)
	assert.Equal(t, []string{"//app:a"}, bridges.targets)
	assert.Equal(t, []collectevidence.BridgeSpec{bridgeSpec(), namedBridge("other")}, bridges.specs)
	assert.Equal(t, []string{"ci"}, bridges.configs)
	assert.Equal(t, 2, result.FindingsCount)
	require.Len(t, result.RawSARIF, 2)
	assert.Len(t, result.SARIFDocs, 2)
}

func TestExecute_MarksBridgeFindingsAsBridgeAndNamesTheToolAfterTheBridge(t *testing.T) {
	bridges := &fakeBridgeCollector{files: map[string][]collectevidence.BridgeFile{"todo": bridgeDocs(validBridgeDoc)}}

	result := executeBridges(t, bridgeHandler(bridges), bridgeSpec())

	require.Len(t, result.Evidences, 1)
	assert.Equal(t, "todo", result.Evidences[0].Source, "the bridge name, not the SARIF driver name, is the tool")
	require.Len(t, result.Findings, 1)
	assert.Equal(t, "bridge", result.Findings[0].Provenance)
	assert.Equal(t, "todo", result.Findings[0].Tool)
	assert.Empty(t, evidencedto.ExtractToolFailures(result.Evidences))
	require.Len(t, result.RawSARIF, 1)
	assert.Equal(t, "bridge", result.RawSARIF[0].Provenance)
	assert.Equal(t, "todo", result.RawSARIF[0].Source)
	assert.Equal(t, "sarif", result.RawSARIF[0].Format)
	assert.Contains(t, string(result.RawSARIF[0].Data), `"provenance":"bridge"`, "emitted SARIF carries the marker in the run property bag")
	assert.Contains(t, string(result.RawSARIF[0].Data), `"bridge":"todo"`)
}

func TestExecute_ABridgeThatFailsToBuildIsAFailedToolExecutionOfThatBridge(t *testing.T) {
	bridges := &fakeBridgeCollector{errs: map[string]error{"todo": errors.New("bazel build failed: boom")}}

	result := executeBridges(t, bridgeHandler(bridges), bridgeSpec())

	failures := evidencedto.ExtractToolFailures(result.Evidences)
	require.Len(t, failures, 1)
	assert.Equal(t, "todo", failures[0].Tool)
	assert.Equal(t, "bridge", failures[0].Provenance)
	assert.False(t, failures[0].Degraded)
	assert.Equal(t, "bazel build failed: boom", failures[0].Reason)
	assert.Empty(t, result.RawSARIF)
}

func TestExecute_AContractViolationFailsTheWholeBridgeAndNamesAtMostThreeFiles(t *testing.T) {
	bridges := &fakeBridgeCollector{files: map[string][]collectevidence.BridgeFile{
		"todo": bridgeDocs(validBridgeDoc, brokenContractDoc, "{nope", brokenContractDoc, brokenContractDoc),
	}}

	result := executeBridges(t, bridgeHandler(bridges), bridgeSpec())

	failures := evidencedto.ExtractToolFailures(result.Evidences)
	require.Len(t, failures, 1)
	assert.Contains(t, failures[0].Reason, "SARIF contract violated in 4 of 5 files")
	assert.Contains(t, failures[0].Reason, "pkg1/x.sarif: runs[0]: results[0]: ruleId must be non-empty")
	assert.Contains(t, failures[0].Reason, "pkg2/x.sarif: not valid SARIF JSON")
	assert.Contains(t, failures[0].Reason, "pkg3/x.sarif")
	assert.NotContains(t, failures[0].Reason, "pkg4/x.sarif", "only the first offending files are listed")
	assert.Contains(t, failures[0].Reason, "and 1 more")
	assert.Empty(t, result.Findings, "no finding of a contract-breaking bridge is ingested, even from its valid files")
	assert.Empty(t, result.RawSARIF)
}

func TestExecute_AnUnsuccessfulInvocationIsAFailureWithItsReason(t *testing.T) {
	doc := `{"runs":[{"tool":{"driver":{"name":"todo"}},"results":[],"invocations":[{"executionSuccessful":false,"toolExecutionNotifications":[{"message":{"text":"tool crashed on a.sh"}}]}]}]}`
	bridges := &fakeBridgeCollector{files: map[string][]collectevidence.BridgeFile{"todo": bridgeDocs(doc)}}

	result := executeBridges(t, bridgeHandler(bridges), bridgeSpec())

	failures := evidencedto.ExtractToolFailures(result.Evidences)
	require.Len(t, failures, 1)
	assert.Equal(t, "todo", failures[0].Tool, "named after the bridge, not the SARIF driver")
	assert.Equal(t, "bridge", failures[0].Provenance)
	assert.Contains(t, failures[0].Reason, "tool crashed on a.sh")
}

func TestExecute_BridgesAreIndependent(t *testing.T) {
	bridges := &fakeBridgeCollector{
		files: map[string][]collectevidence.BridgeFile{"other": bridgeDocs(validBridgeDoc)},
		errs:  map[string]error{"todo": errors.New("boom")},
	}

	result := executeBridges(t, bridgeHandler(bridges), bridgeSpec(), namedBridge("other"))

	assert.Len(t, evidencedto.ExtractToolFailures(result.Evidences), 1)
	assert.Len(t, result.Findings, 1)
	assert.Equal(t, []string{"todo", "other"}, bridges.called)
}

func TestExecute_ABridgeFailureIsAToolExecutionThatConvertsToDomain(t *testing.T) {
	bridges := &fakeBridgeCollector{errs: map[string]error{"todo": errors.New("boom")}}

	result := executeBridges(t, bridgeHandler(bridges), bridgeSpec())

	require.Len(t, result.Evidences, 1)
	assert.Equal(t, evidence.SubtypeToolExecution.String(), result.Evidences[0].Subtype)
	_, err := evidencedto.EvidenceToDomain(result.Evidences[0])
	require.NoError(t, err)
}

type unmarkableSubmissions struct{ *sarif.BridgeSubmissions }

func (unmarkableSubmissions) MarkAsBridge([]byte, string) ([]byte, error) {
	return nil, errors.New("cannot mark")
}

func TestExecute_AReportThatCannotBeReadIsAFailedExecutionOfThatBridgeNamingTheFile(t *testing.T) {
	bridges := &fakeBridgeCollector{files: map[string][]collectevidence.BridgeFile{"todo": bridgeDocs(validBridgeDoc)}}
	handler := newHandlerWith(&fakeFindingsCollector{},
		collectevidence.WithBridgeCollector(bridges, unmarkableSubmissions{sarif.NewBridgeSubmissions()}))

	result := executeBridges(t, handler, bridgeSpec())

	failures := evidencedto.ExtractToolFailures(result.Evidences)
	require.Len(t, failures, 1)
	assert.Equal(t, "pkg0/x.sarif: cannot mark", failures[0].Reason)
	assert.Empty(t, result.RawSARIF)
}

func TestExecute_DoesNotReparseBridgeSARIFForToolExecutions(t *testing.T) {
	parser := &countingToolExecParser{}
	bridges := &fakeBridgeCollector{files: map[string][]collectevidence.BridgeFile{"todo": bridgeDocs(validBridgeDoc)}}

	executeBridges(t, bridgeHandler(bridges, collectevidence.WithToolExecutionParser(parser)), bridgeSpec())

	assert.Zero(t, parser.calls, "the bridge failures were already turned into bridge-marked tool executions")
}

func TestExecute_SkipsBridgeCollectorWhenProjectDeclaresNone(t *testing.T) {
	bridges := &fakeBridgeCollector{}

	executeBridges(t, bridgeHandler(bridges))

	assert.Empty(t, bridges.called)
}

func TestWithBridgeCollector_RequiresBothCollaborators(t *testing.T) {
	assert.Panics(t, func() { collectevidence.WithBridgeCollector(nil, sarif.NewBridgeSubmissions()) })
	assert.Panics(t, func() { collectevidence.WithBridgeCollector(&fakeBridgeCollector{}, nil) })
}

func TestCommandBridgesAreDefensivelyCopied(t *testing.T) {
	const tampered = "tampered"
	specs := []collectevidence.BridgeSpec{bridgeSpec()}
	cmd, err := collectevidence.NewCommand("/ws", "//app/...", "app", "main", nil, true, collectevidence.WithBridges(specs))
	require.NoError(t, err)

	specs[0].Name = tampered
	cmd.Bridges()[0].Name = tampered

	assert.Equal(t, "todo", cmd.Bridges()[0].Name)
}

type ofTheWorkspace interface{ OfTheWorkspace() bool }

func TestExecute_ABridgeCutByTheEndOfTheRunStopsTheWorkspaceInsteadOfNotReporting(t *testing.T) {
	expired, cancel := context.WithCancel(context.Background())
	cancel()
	bridges := &fakeBridgeCollector{errs: map[string]error{"todo": errors.New("signal: killed")}}
	cmd, err := collectevidence.NewCommand("/ws", "//app/...", "app", "main", nil, true, collectevidence.WithBridges([]collectevidence.BridgeSpec{bridgeSpec()}))
	require.NoError(t, err)

	_, err = bridgeHandler(bridges).Execute(expired, cmd)

	var stops ofTheWorkspace
	require.ErrorAs(t, err, &stops)
	assert.True(t, stops.OfTheWorkspace())
	assert.Contains(t, err.Error(), "interrupted")
	assert.Contains(t, err.Error(), "todo")
}

func TestABridgeSaysInWhichPackagesItReportedOnceEach(t *testing.T) {
	files := bridgeDocs(validBridgeDoc, validBridgeDoc, validBridgeDoc)
	files[0].Package, files[1].Package, files[2].Package = "app/b", "app/a", "app/b"
	handler := bridgeHandler(&fakeBridgeCollector{files: map[string][]collectevidence.BridgeFile{"todo": files}})

	result := executeBridges(t, handler, bridgeSpec())

	assert.Equal(t, map[string][]string{"todo": {"app/a", "app/b"}}, result.PackagesBySource)
}

func TestABridgeThatFailedToBeIngestedReportedOnNoTarget(t *testing.T) {
	files := bridgeDocs(brokenContractDoc)
	files[0].Package = "app"
	handler := bridgeHandler(&fakeBridgeCollector{files: map[string][]collectevidence.BridgeFile{"todo": files}})

	result := executeBridges(t, handler, bridgeSpec())

	assert.Empty(t, result.PackagesBySource)
}
