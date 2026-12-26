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

func TestExtractFindingsDeduplicatesByFingerprint(t *testing.T) {
	evidences := []evidencedto.Evidence{
		{Findings: []evidencedto.Finding{
			{RuleID: "errcheck", FingerprintID: "aaa", FilePath: "handler.go", Line: 10},
			{RuleID: "revive", FingerprintID: "bbb", FilePath: "handler.go", Line: 1},
		}},
		{Findings: []evidencedto.Finding{
			{RuleID: "errcheck", FingerprintID: "aaa", FilePath: "handler.go", Line: 10},
			{RuleID: "errcheck", FingerprintID: "ccc", FilePath: "handler_test.go", Line: 5},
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
			{RuleID: "r1", FingerprintID: "fp1"},
			{RuleID: "r2", FingerprintID: "fp2"},
		}},
		{Findings: []evidencedto.Finding{
			{RuleID: "r1-dup", FingerprintID: "fp1"},
			{RuleID: "r3", FingerprintID: "fp3"},
		}},
	}

	got := evidencedto.ExtractFindings(evidences)

	require.Len(t, got, 3)
	assert.Equal(t, "r1", got[0].RuleID, "first-seen wins for duplicate fingerprint")
	assert.Equal(t, "r2", got[1].RuleID)
	assert.Equal(t, "r3", got[2].RuleID)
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

func TestNewViolationsKeepsEveryViolationWhoseIDIsNew(t *testing.T) {
	violations := []evidencedto.Violation{
		{Rule: "layer", SourcePkg: "a", TargetPkg: "b", Message: "existing"},
		{Rule: "layer", SourcePkg: "c", TargetPkg: "d", Message: "new one"},
		{Rule: "layer", SourcePkg: "c", TargetPkg: "d", Message: "new one again"},
		{Rule: "dep", SourcePkg: "e", TargetPkg: "f", Message: "also new"},
	}
	newIDs := map[string]bool{"layer:c:d": true, "dep:e:f": true}

	got := evidencedto.NewViolations(violations, newIDs)

	require.Len(t, got, 3)
	assert.Equal(t, "new one", got[0].Message)
	assert.Equal(t, "new one again", got[1].Message)
	assert.Equal(t, "also new", got[2].Message)
}

func TestNewViolationsOfNothingIsNothing(t *testing.T) {
	assert.Empty(t, evidencedto.NewViolations(nil, map[string]bool{"x:y:z": true}))
	assert.Empty(t, evidencedto.NewViolations([]evidencedto.Violation{{Rule: "a", SourcePkg: "b", TargetPkg: "c"}}, nil))
}

func TestExtractFindingsKeepsTheWorstSeverityOfOneFingerprint(t *testing.T) {
	for name, severities := range map[string][2]string{
		"the worst comes last":  {"note", "error"},
		"the worst comes first": {"error", "note"},
	} {
		t.Run(name, func(t *testing.T) {
			evidences := []evidencedto.Evidence{
				{Findings: []evidencedto.Finding{{RuleID: "r", FingerprintID: "aaa", Severity: severities[0]}, {RuleID: "other", FingerprintID: "bbb", Severity: "warning"}}},
				{Findings: []evidencedto.Finding{{RuleID: "r", FingerprintID: "aaa", Severity: severities[1]}}},
			}

			got := evidencedto.ExtractFindings(evidences)

			require.Len(t, got, 2)
			assert.Equal(t, "aaa", got[0].FingerprintID)
			assert.Equal(t, "error", got[0].Severity)
			assert.Equal(t, "bbb", got[1].FingerprintID)
		})
	}
}
