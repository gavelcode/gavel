package sarif_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/judge/output/sarif"
)

type document struct {
	Schema  string `json:"$schema"`
	Version string `json:"version"`
	Runs    []struct {
		Tool struct {
			Driver struct {
				Name  string `json:"name"`
				Rules []struct {
					ID string `json:"id"`
				} `json:"rules"`
			} `json:"driver"`
		} `json:"tool"`
		Invocations []struct {
			ExecutionSuccessful bool `json:"executionSuccessful"`
			Notifications       []struct {
				Level   string `json:"level"`
				Message struct {
					Text string `json:"text"`
				} `json:"message"`
			} `json:"toolExecutionNotifications"`
		} `json:"invocations"`
		Results []struct {
			RuleID  string `json:"ruleId"`
			Level   string `json:"level"`
			Message struct {
				Text string `json:"text"`
			} `json:"message"`
			Locations []struct {
				PhysicalLocation struct {
					ArtifactLocation struct {
						URI string `json:"uri"`
					} `json:"artifactLocation"`
					Region *struct {
						StartLine int `json:"startLine"`
					} `json:"region"`
				} `json:"physicalLocation"`
			} `json:"locations"`
			PartialFingerprints map[string]string `json:"partialFingerprints"`
		} `json:"results"`
	} `json:"runs"`
}

func written(t *testing.T, findings []evidencedto.Finding) document {
	t.Helper()
	return writtenReport(t, sarif.Report{Findings: findings})
}

func writtenReport(t *testing.T, report sarif.Report) document {
	t.Helper()
	path := filepath.Join(t.TempDir(), "nested", "report.sarif")
	require.NoError(t, sarif.Write(path, report))
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	var doc document
	require.NoError(t, json.Unmarshal(raw, &doc))
	return doc
}

func TestWriteMakesOneRunPerTool(t *testing.T) {
	doc := written(t, []evidencedto.Finding{
		{Tool: "revive", RuleID: "r1", Severity: "warning", FilePath: "a.go", Line: 3, Message: "m1", FingerprintID: "f1"},
		{Tool: "pmd", RuleID: "p1", Severity: "error", FilePath: "A.java", Line: 4, Message: "m2", FingerprintID: "f2"},
		{Tool: "revive", RuleID: "r2", Severity: "note", FilePath: "b.go", Line: 1, Message: "m3", FingerprintID: "f3"},
	})

	require.Len(t, doc.Runs, 2)
	assert.Equal(t, "2.1.0", doc.Version)
	assert.Equal(t, "pmd", doc.Runs[0].Tool.Driver.Name)
	assert.Equal(t, "revive", doc.Runs[1].Tool.Driver.Name)
	assert.Len(t, doc.Runs[1].Results, 2)
	assert.Len(t, doc.Runs[1].Tool.Driver.Rules, 2)
}

func TestWriteKeepsPathsRelativeToTheWorkspace(t *testing.T) {
	doc := written(t, []evidencedto.Finding{{Tool: "revive", RuleID: "r1", Severity: "warning", FilePath: "core/a.go", Line: 3, Message: "m"}})

	location := doc.Runs[0].Results[0].Locations[0].PhysicalLocation
	assert.Equal(t, "core/a.go", location.ArtifactLocation.URI)
	require.NotNil(t, location.Region)
	assert.Equal(t, 3, location.Region.StartLine)
}

func TestWriteSaysAFindingOnceWhateverTheTargetsThatSawIt(t *testing.T) {
	same := evidencedto.Finding{Tool: "revive", RuleID: "r1", Severity: "warning", FilePath: "a.go", Line: 3, Message: "m", FingerprintID: "f1"}

	doc := written(t, []evidencedto.Finding{same, same})

	assert.Len(t, doc.Runs[0].Results, 1)
}

func TestWriteMapsSeveritiesToLevelsAndKeepsTheFingerprint(t *testing.T) {
	doc := written(t, []evidencedto.Finding{
		{Tool: "t", RuleID: "a", Severity: "error", FilePath: "a.go", Message: "m", FingerprintID: "f1"},
		{Tool: "t", RuleID: "b", Severity: "warning", FilePath: "a.go", Line: 2, Message: "m", FingerprintID: "f2"},
		{Tool: "t", RuleID: "c", Severity: "note", FilePath: "a.go", Line: 3, Message: "m", FingerprintID: "f3"},
	})

	levels := make([]string, 0, len(doc.Runs[0].Results))
	for _, result := range doc.Runs[0].Results {
		levels = append(levels, result.Level)
	}
	assert.Equal(t, []string{"error", "warning", "note"}, levels)
	assert.Equal(t, "f1", doc.Runs[0].Results[0].PartialFingerprints["gavel/v1"])
	assert.Nil(t, doc.Runs[0].Results[0].Locations[0].PhysicalLocation.Region, "a finding without a line has no region")
}

func TestWriteWithoutFindingsWritesADocumentWithoutRuns(t *testing.T) {
	doc := written(t, nil)

	assert.Equal(t, "2.1.0", doc.Version)
	assert.Empty(t, doc.Runs)
}

func TestWriteCreatesTheDirectoryAndSaysWhyItCannot(t *testing.T) {
	err := sarif.Write("/dev/null/bad/report.sarif", sarif.Report{})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "create directory")
}

func TestWriteHasARunForAToolThatLookedAndFoundNothing(t *testing.T) {
	doc := writtenReport(t, sarif.Report{
		ReportedTools: []string{"pmd", "revive"},
		Findings:      []evidencedto.Finding{{Tool: "revive", RuleID: "r1", Severity: "warning", FilePath: "a.go", Line: 3, Message: "m"}},
	})

	require.Len(t, doc.Runs, 2)
	assert.Equal(t, "pmd", doc.Runs[0].Tool.Driver.Name)
	assert.NotNil(t, doc.Runs[0].Results)
	assert.Empty(t, doc.Runs[0].Results)
	assert.Equal(t, "revive", doc.Runs[1].Tool.Driver.Name)
	assert.Len(t, doc.Runs[1].Results, 1)
}

func TestWriteHasARunForEachToolOfACleanProject(t *testing.T) {
	doc := writtenReport(t, sarif.Report{ReportedTools: []string{"pmd"}})

	require.Len(t, doc.Runs, 1)
	assert.Equal(t, "pmd", doc.Runs[0].Tool.Driver.Name)
	assert.Empty(t, doc.Runs[0].Results)
}

func TestWriteNamesARunOfATheToolTheSameWithAndWithoutFindings(t *testing.T) {
	doc := writtenReport(t, sarif.Report{
		ReportedTools: []string{"spotbugs"},
		Findings:      []evidencedto.Finding{{Tool: "SpotBugs", RuleID: "r1", Severity: "warning", FilePath: "A.java", Line: 3, Message: "m"}},
	})

	require.Len(t, doc.Runs, 1)
	assert.Equal(t, "spotbugs", doc.Runs[0].Tool.Driver.Name)
	assert.Len(t, doc.Runs[0].Results, 1)
}

func TestWriteSaysThatAToolThatFailedDidNotLookAtEverything(t *testing.T) {
	doc := writtenReport(t, sarif.Report{
		ReportedTools: []string{"pmd"},
		ToolFailures:  []evidencedto.ToolFailure{{Tool: "pmd", Reason: "analysis incomplete"}, {Tool: "eslint", Reason: "no SARIF produced"}},
	})

	require.Len(t, doc.Runs, 2)
	for _, each := range doc.Runs {
		require.Len(t, each.Invocations, 1, each.Tool.Driver.Name)
		assert.False(t, each.Invocations[0].ExecutionSuccessful)
		require.Len(t, each.Invocations[0].Notifications, 1)
		assert.Equal(t, "error", each.Invocations[0].Notifications[0].Level)
	}
	assert.Equal(t, "eslint", doc.Runs[0].Tool.Driver.Name)
	assert.Equal(t, "no SARIF produced", doc.Runs[0].Invocations[0].Notifications[0].Message.Text)
}

func TestWriteSaysThatAToolThatAnalysedOnlyPartDidRunWithAWarning(t *testing.T) {
	doc := writtenReport(t, sarif.Report{
		ToolFailures: []evidencedto.ToolFailure{
			{Tool: "pmd", Reason: "analysed 3 of 5 files", Degraded: true},
			{Tool: "eslint", Reason: "analysed part", Degraded: true},
			{Tool: "eslint", Reason: "no SARIF produced"},
		},
	})

	require.Len(t, doc.Runs, 2)
	eslint, pmd := doc.Runs[0], doc.Runs[1]
	require.Len(t, pmd.Invocations, 1)
	assert.True(t, pmd.Invocations[0].ExecutionSuccessful)
	require.Len(t, pmd.Invocations[0].Notifications, 1)
	assert.Equal(t, "warning", pmd.Invocations[0].Notifications[0].Level)
	require.Len(t, eslint.Invocations, 1)
	assert.False(t, eslint.Invocations[0].ExecutionSuccessful, "one tool that failed outright makes the execution failed")
	levels := []string{eslint.Invocations[0].Notifications[0].Level, eslint.Invocations[0].Notifications[1].Level}
	assert.ElementsMatch(t, []string{"warning", "error"}, levels)
}

func TestWriteGivesAPathAsARelativeURI(t *testing.T) {
	doc := written(t, []evidencedto.Finding{{Tool: "t", RuleID: "a", Severity: "error", FilePath: "/apps/my app/a#b.go", Line: 1, Message: "m"}})

	assert.Equal(t, "apps/my%20app/a%23b.go", doc.Runs[0].Results[0].Locations[0].PhysicalLocation.ArtifactLocation.URI)
}
