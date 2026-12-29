package evidencedto_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
)

func toDTO(t *testing.T, held casefileagg.Evidence) evidencedto.Evidence {
	t.Helper()
	made, err := evidencedto.FromContent(held.Subtype(), held.Source().String(), held.Content(), held.CollectedAt())
	require.NoError(t, err)
	made.ID = held.ID().String()
	return made
}

func TestExtractFindings(t *testing.T) {
	evidences := []evidencedto.Evidence{
		{Findings: []evidencedto.Finding{{RuleID: "r1"}, {RuleID: "r2"}}},
		{Findings: []evidencedto.Finding{{RuleID: "r3"}}},
		{Subtype: "coverage"},
	}

	got := evidencedto.ExtractFindings(evidences)

	require.Len(t, got, 3)
	assert.Equal(t, "r1", got[0].RuleID)
	assert.Equal(t, "r3", got[2].RuleID)
}

func TestExtractFindings_Empty(t *testing.T) {
	got := evidencedto.ExtractFindings(nil)
	assert.Nil(t, got)
}

func reported(rule, fingerprint, file string, line int, severity string) evidencedto.Finding {
	return evidencedto.Finding{Tool: "revive", RuleID: rule, Severity: severity, FilePath: file, Line: line, Message: "m", FingerprintID: fingerprint}
}

func TestExtractFindingsDeduplicatesByFingerprint(t *testing.T) {
	evidences := []evidencedto.Evidence{
		{Findings: []evidencedto.Finding{
			reported("errcheck", "aaa", "handler.go", 10, "error"),
			reported("revive", "bbb", "handler.go", 1, "error"),
		}},
		{Findings: []evidencedto.Finding{
			reported("errcheck", "aaa", "handler.go", 10, "error"),
			reported("errcheck", "ccc", "handler_test.go", 5, "error"),
		}},
	}

	got := evidencedto.ExtractFindings(evidences)

	require.Len(t, got, 3, "duplicate fingerprint 'aaa' must be collapsed")
	fingerprints := make([]string, len(got))
	for i, f := range got {
		fingerprints[i] = f.FingerprintID
	}
	assert.ElementsMatch(t, []string{"aaa", "bbb", "ccc"}, fingerprints)
}

func TestExtractFindingsPreservesOrderFirstSeen(t *testing.T) {
	evidences := []evidencedto.Evidence{
		{Findings: []evidencedto.Finding{
			reported("r1", "fp1", "a.go", 1, "error"),
			reported("r2", "fp2", "a.go", 2, "error"),
		}},
		{Findings: []evidencedto.Finding{
			reported("r1", "fp1", "a.go", 1, "error"),
			reported("r3", "fp3", "a.go", 3, "error"),
		}},
	}

	got := evidencedto.ExtractFindings(evidences)

	require.Len(t, got, 3)
	assert.Equal(t, "r1", got[0].RuleID)
	assert.Equal(t, "r2", got[1].RuleID)
	assert.Equal(t, "r3", got[2].RuleID)
}

func TestExtractFindingsKeepsTheSameOneThatTheDomainKeepsWhenTheSeverityIsEqual(t *testing.T) {
	evidences := []evidencedto.Evidence{
		{Findings: []evidencedto.Finding{reported("r1", "fp1", "a.go", 20, "warning")}},
		{Findings: []evidencedto.Finding{reported("r1", "fp1", "a.go", 10, "warning")}},
	}

	got := evidencedto.ExtractFindings(evidences)

	require.Len(t, got, 1)
	assert.Equal(t, 10, got[0].Line, "the finding that comes first in the file, as the server keeps it")
}

func TestExtractViolations_NilEvidence(t *testing.T) {
	got := evidencedto.ExtractViolations(nil)
	assert.Nil(t, got)
}

func TestExtractViolations_NoArchitecture(t *testing.T) {
	ev := &evidencedto.Evidence{Subtype: "code_quality"}
	got := evidencedto.ExtractViolations(ev)
	assert.Nil(t, got)
}

func TestExtractViolations_WithViolations(t *testing.T) {
	evidence := &evidencedto.Evidence{
		Architecture: &evidencedto.Architecture{
			Violations: []evidencedto.Violation{
				{Rule: "LayerRule", SourcePkg: "api", TargetPkg: "auth"},
			},
		},
	}

	got := evidencedto.ExtractViolations(evidence)

	require.Len(t, got, 1)
	assert.Equal(t, "LayerRule", got[0].Rule)
}

func TestViolationID(t *testing.T) {
	violation := evidencedto.Violation{Rule: "layer", SourcePkg: "api", TargetPkg: "domain"}

	assert.Equal(t, "layer:api:domain", violation.ID())
}

func TestExtractFindingsKeepsTheWorstSeverityOfOneFingerprint(t *testing.T) {
	for name, severities := range map[string][2]string{
		"the worst comes last":  {"note", "error"},
		"the worst comes first": {"error", "note"},
	} {
		t.Run(name, func(t *testing.T) {
			evidences := []evidencedto.Evidence{
				{Findings: []evidencedto.Finding{reported("r", "aaa", "a.go", 1, severities[0]), reported("other", "bbb", "a.go", 2, "warning")}},
				{Findings: []evidencedto.Finding{reported("r", "aaa", "a.go", 1, severities[1])}},
			}

			got := evidencedto.ExtractFindings(evidences)

			require.Len(t, got, 2)
			assert.Equal(t, "aaa", got[0].FingerprintID)
			assert.Equal(t, "error", got[0].Severity)
			assert.Equal(t, "bbb", got[1].FingerprintID)
		})
	}
}
