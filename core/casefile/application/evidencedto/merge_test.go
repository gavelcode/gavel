package evidencedto_test

import (
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/circumstances"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var mergedAt = time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)

func found(tool, fingerprint, severity, provenance string) evidencedto.Finding {
	return evidencedto.Finding{
		Tool: tool, RuleID: "rule", Severity: severity, FilePath: fingerprint + ".go", Line: 3,
		Message: "message " + fingerprint, FingerprintID: fingerprint, Provenance: provenance,
	}
}

var evidenceCounter int

func byTool(source string, findings ...evidencedto.Finding) evidencedto.Evidence {
	evidenceCounter++
	return evidencedto.Evidence{
		ID:      fmt.Sprintf("00000000-0000-4000-8000-%012d", evidenceCounter),
		Subtype: "code_quality", Source: source, CollectedAt: mergedAt, Findings: findings,
	}
}

func TestMergeFindingsKeepsOneEvidenceForEachSourceAndProvenance(t *testing.T) {
	evidences := []evidencedto.Evidence{
		byTool("golangci-lint", found("golangci-lint", "a", "error", "catalog")),
		byTool("revive", found("revive", "b", "warning", "catalog")),
		byTool("golangci-lint", found("golangci-lint", "c", "error", "catalog")),
		byTool("golangci-lint", found("golangci-lint", "d", "error", "bridge")),
		{Subtype: "coverage", Source: "bazel", CollectedAt: mergedAt, Coverage: &evidencedto.Coverage{TotalLines: 10, CoveredLines: 5}},
	}

	merged := evidencedto.MergeFindings(evidences, evidencedto.MaxEvidenceBytes)

	require.Len(t, merged, 4)
	assert.Equal(t, "golangci-lint", merged[0].Source)
	assert.Equal(t, []string{"a", "c"}, fingerprintsOf(merged[0]))
	assert.Equal(t, "revive", merged[1].Source)
	assert.Equal(t, "golangci-lint", merged[2].Source)
	assert.Equal(t, []string{"d"}, fingerprintsOf(merged[2]))
	assert.NotNil(t, merged[3].Coverage)
	assert.Equal(t, evidences[0].ID, merged[0].ID)
}

func TestMergeFindingsKeepsAnEvidenceThatHadNoFindingsAsAnEmptyList(t *testing.T) {
	empty := evidencedto.Evidence{Subtype: "code_quality", Source: "revive", CollectedAt: mergedAt, Findings: []evidencedto.Finding{}}

	merged := evidencedto.MergeFindings([]evidencedto.Evidence{empty, empty}, evidencedto.MaxEvidenceBytes)

	require.Len(t, merged, 1)
	assert.NotNil(t, merged[0].Findings)
	assert.Empty(t, merged[0].Findings)
}

func TestMergeFindingsCollapsesTheFindingsTheEvidencesRepeat(t *testing.T) {
	merged := evidencedto.MergeFindings([]evidencedto.Evidence{
		byTool("revive", found("revive", "a", "warning", "catalog")),
		byTool("revive", found("revive", "a", "error", "catalog"), found("revive", "b", "warning", "catalog")),
	}, evidencedto.MaxEvidenceBytes)

	require.Len(t, merged, 1)
	assert.Equal(t, []string{"a", "b"}, fingerprintsOf(merged[0]))
	assert.Equal(t, "error", merged[0].Findings[0].Severity)
}

func TestMergeFindingsSplitsWhenAnEvidenceWouldGrowPastTheLimit(t *testing.T) {
	evidences := make([]evidencedto.Evidence, 0, 6)
	for index := range 6 {
		evidences = append(evidences, byTool("revive", found("revive", fmt.Sprintf("f%d", index), "warning", "catalog")))
	}
	limit := evidencedto.EstimatedBytes(byTool("revive", evidences[0].Findings[0], evidences[1].Findings[0])) + 1

	merged := evidencedto.MergeFindings(evidences, limit)

	require.Len(t, merged, 3)
	for _, part := range merged {
		assert.Len(t, part.Findings, 2)
		assert.LessOrEqual(t, evidencedto.EstimatedBytes(part), limit)
	}
	assert.Equal(t, []string{"f0", "f1"}, fingerprintsOf(merged[0]))
	assert.Equal(t, []string{"f4", "f5"}, fingerprintsOf(merged[2]))
}

func TestMergeFindingsSplitsOneEvidenceThatIsBiggerThanTheLimit(t *testing.T) {
	huge := byTool("revive", found("revive", "a", "warning", "catalog"), found("revive", "b", "warning", "catalog"), found("revive", "c", "warning", "catalog"))
	single := evidencedto.EstimatedBytes(byTool("revive", found("revive", "a", "warning", "catalog")))

	merged := evidencedto.MergeFindings([]evidencedto.Evidence{huge}, single+single/2)

	require.Len(t, merged, 3)
}

func TestMergeFindingsNeverMakesTheSameVerdictAsTheEvidencesApart(t *testing.T) {
	apart := []evidencedto.Evidence{
		byTool("golangci-lint", found("golangci-lint", "a", "error", "catalog"), found("golangci-lint", "b", "warning", "catalog")),
		byTool("revive", found("revive", "c", "error", "catalog")),
		byTool("golangci-lint", found("golangci-lint", "b", "error", "catalog"), found("golangci-lint", "d", "warning", "catalog")),
		byTool("golangci-lint", found("golangci-lint", "e", "error", "bridge")),
		{Subtype: "code_quality", Source: "revive", CollectedAt: mergedAt, Findings: []evidencedto.Finding{}},
		{Subtype: "tool_execution", Source: "semgrep", CollectedAt: mergedAt, ToolExecution: &evidencedto.ToolExecution{Failures: []evidencedto.ToolFailure{{Tool: "semgrep", Reason: "crashed", Degraded: true, Provenance: "catalog"}}}},
		byTool("revive", found("revive", "f", "warning", "catalog")),
	}
	together := evidencedto.MergeFindings(apart, evidencedto.MaxEvidenceBytes)
	require.Less(t, len(together), len(apart))

	before := judged(t, apart)
	after := judged(t, together)

	assert.Equal(t, before, after)
}

func judged(t *testing.T, evidences []evidencedto.Evidence) string {
	t.Helper()
	commit, err := casefilevo.NewCommitSHA("abc123")
	require.NoError(t, err)
	branch, err := casefilevo.NewBranch("main")
	require.NoError(t, err)
	caseFile, err := casefileagg.NewCaseFile(tenant.LocalTenantID, projectvo.NewProjectID(uuid.New()), commit, branch, mergedAt, mergedAt)
	require.NoError(t, err)
	for _, each := range evidences {
		held, err := evidencedto.EvidenceToDomain(each)
		require.NoError(t, err)
		require.NoError(t, caseFile.AddEvidence(held, mergedAt))
	}
	maxErrors, err := qualitygate.NewCountBySeverity(0, 5, 5)
	require.NoError(t, err)
	rule, err := qualitygate.NewRule(evidence.SubtypeCodeQuality, maxErrors)
	require.NoError(t, err)
	gate, err := qualitygate.NewGate([]qualitygate.Rule{rule})
	require.NoError(t, err)
	result, _, err := caseFile.Judge(gate, circumstances.New(), mergedAt)
	require.NoError(t, err)
	observed, err := caseFile.Observed()
	require.NoError(t, err)
	var out strings.Builder
	fmt.Fprintf(&out, "outcome=%s\n", result.Outcome())
	for _, ruling := range result.Rulings() {
		fmt.Fprintf(&out, "ruling %s %s %q\n", ruling.Subtype(), ruling.State(), ruling.Detail())
	}
	fingerprints, err := caseFile.Findings()
	require.NoError(t, err)
	listed := make([]string, 0, len(fingerprints))
	for _, each := range fingerprints {
		listed = append(listed, fmt.Sprintf("finding %s %s %s\n", each.ID().Value(), each.Severity(), each.Provenance()))
	}
	sort.Strings(listed)
	out.WriteString(strings.Join(listed, ""))
	for _, fingerprint := range observed.Fingerprints() {
		origin, _ := observed.Findings().Origins()[fingerprint].Source()
		fmt.Fprintf(&out, "standing %s from %s\n", fingerprint, origin)
	}
	return out.String()
}

func fingerprintsOf(held evidencedto.Evidence) []string {
	out := make([]string, 0, len(held.Findings))
	for _, each := range held.Findings {
		out = append(out, each.FingerprintID)
	}
	return out
}
