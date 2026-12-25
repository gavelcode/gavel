package casefile_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
)

func evidenceWithID(t *testing.T, id casefileagg.EvidenceID, subtype evidence.Subtype, source string, content evidence.Content, collectedAt time.Time) casefileagg.Evidence {
	t.Helper()
	made, err := casefileagg.ReconstituteEvidence(id, subtype, evidenceSource(t, source), content, collectedAt)
	require.NoError(t, err)
	return made
}

func findingsContentOf(t *testing.T, fingerprints ...string) finding.Content {
	t.Helper()
	findings := make([]finding.Finding, 0, len(fingerprints))
	for _, value := range fingerprints {
		fp, err := finding.NewFingerprintID(value)
		require.NoError(t, err)
		made, err := finding.NewFinding("pmd", "rule1", finding.SeverityWarning, "file.go", 1, "msg", fp)
		require.NoError(t, err)
		findings = append(findings, made)
	}
	content, err := finding.NewContent(evidence.SubtypeCodeQuality, findings)
	require.NoError(t, err)
	return content
}

func TestAddingAnEvidenceTheCaseFileHoldsWithTheSameValuesChangesNothing(t *testing.T) {
	caseF := mustNewCaseFile(t)
	id := casefileagg.NewEvidenceID(uuid.New())
	first := evidenceWithID(t, id, evidence.SubtypeCodeQuality, "pmd", findingsContentOf(t, "a", "b"), testTime)
	again := evidenceWithID(t, id, evidence.SubtypeCodeQuality, "pmd", findingsContentOf(t, "a", "b"), testTime.Add(time.Hour))
	require.NoError(t, caseF.AddEvidence(first, testTime))
	eventsBefore := len(caseF.Events())

	err := caseF.AddEvidence(again, testTime)

	require.NoError(t, err)
	require.Len(t, caseF.Evidences(), 1)
	assert.Equal(t, testTime, caseF.Evidences()[0].CollectedAt())
	assert.Len(t, caseF.Events(), eventsBefore)
}

func TestAddingAnEvidenceWithTheIdOfAnotherThatSaysSomethingElseIsAConflict(t *testing.T) {
	evidenceID := casefileagg.NewEvidenceID(uuid.New())
	held := evidenceWithID(t, evidenceID, evidence.SubtypeCodeQuality, "pmd", findingsContentOf(t, "a", "b"), testTime)
	tests := map[string]casefileagg.Evidence{
		"other content": evidenceWithID(t, evidenceID, evidence.SubtypeCodeQuality, "pmd", findingsContentOf(t, "a"), testTime),
		"other order":   evidenceWithID(t, evidenceID, evidence.SubtypeCodeQuality, "pmd", findingsContentOf(t, "b", "a"), testTime),
		"other source":  evidenceWithID(t, evidenceID, evidence.SubtypeCodeQuality, "spotbugs", findingsContentOf(t, "a", "b"), testTime),
		"other subtype": evidenceWithID(t, evidenceID, evidence.SubtypeCoverage, "pmd", validCoverageContent(t), testTime),
	}
	for name, received := range tests {
		t.Run(name, func(t *testing.T) {
			caseF := mustNewCaseFile(t)
			require.NoError(t, caseF.AddEvidence(held, testTime))
			eventsBefore := len(caseF.Events())

			err := caseF.AddEvidence(received, testTime)

			require.ErrorIs(t, err, casefileagg.ErrEvidenceDiffers)
			assert.Contains(t, err.Error(), evidenceID.String())
			require.Len(t, caseF.Evidences(), 1)
			assert.Equal(t, held.Content(), caseF.Evidences()[0].Content())
			assert.Len(t, caseF.Events(), eventsBefore)
		})
	}
}

func TestACaseFileTellsWhetherItHoldsAnEvidenceId(t *testing.T) {
	caseF := mustNewCaseFile(t)
	held := evidenceWithID(t, casefileagg.NewEvidenceID(uuid.New()), evidence.SubtypeCodeQuality, "pmd", findingsContentOf(t, "a"), testTime)
	require.NoError(t, caseF.AddEvidence(held, testTime))

	assert.True(t, caseF.HoldsEvidence(held.ID()))
	assert.False(t, caseF.HoldsEvidence(casefileagg.NewEvidenceID(uuid.New())))
}
