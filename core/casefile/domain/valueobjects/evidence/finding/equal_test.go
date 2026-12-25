package finding_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
)

func findingWith(t *testing.T, change func(fields *findingFields)) finding.Finding {
	t.Helper()
	fields := findingFields{tool: "pmd", rule: "Unused", severity: finding.SeverityWarning, file: "A.java", line: 3, message: "unused", fingerprint: "fp-1", provenance: evidence.ProvenanceCatalog}
	if change != nil {
		change(&fields)
	}
	fingerprint, err := finding.NewFingerprintID(fields.fingerprint)
	require.NoError(t, err)
	made, err := finding.NewFinding(fields.tool, fields.rule, fields.severity, fields.file, fields.line, fields.message, fingerprint)
	require.NoError(t, err)
	return made.WithProvenance(fields.provenance)
}

type findingFields struct {
	tool, rule, file, message, fingerprint string
	severity                               finding.Severity
	line                                   int
	provenance                             evidence.Provenance
}

func contentOf(t *testing.T, subtype evidence.Subtype, findings ...finding.Finding) finding.Content {
	t.Helper()
	content, err := finding.NewContent(subtype, findings)
	require.NoError(t, err)
	return content
}

const otherFingerprint = "fp-2"

func TestContentIsEqualToAnotherThatSaysTheSameInTheSameOrder(t *testing.T) {
	first := findingWith(t, nil)
	second := findingWith(t, func(fields *findingFields) { fields.fingerprint = otherFingerprint })

	assert.True(t, contentOf(t, evidence.SubtypeCodeQuality, first, second).Equal(contentOf(t, evidence.SubtypeCodeQuality, first, second)))
	assert.True(t, contentOf(t, evidence.SubtypeCodeQuality).Equal(contentOf(t, evidence.SubtypeCodeQuality)))
}

func TestContentIsNotEqualWhenAnyValueOfAFindingDiffers(t *testing.T) {
	changes := map[string]func(fields *findingFields){
		"tool":        func(fields *findingFields) { fields.tool = "spotbugs" },
		"rule":        func(fields *findingFields) { fields.rule = "Other" },
		"severity":    func(fields *findingFields) { fields.severity = finding.SeverityError },
		"file":        func(fields *findingFields) { fields.file = "B.java" },
		"line":        func(fields *findingFields) { fields.line = 4 },
		"message":     func(fields *findingFields) { fields.message = "other" },
		"provenance":  func(fields *findingFields) { fields.provenance = evidence.ProvenanceBridge },
		"fingerprint": func(fields *findingFields) { fields.fingerprint = otherFingerprint },
	}
	original := contentOf(t, evidence.SubtypeCodeQuality, findingWith(t, nil))
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			assert.False(t, original.Equal(contentOf(t, evidence.SubtypeCodeQuality, findingWith(t, change))))
		})
	}
}

func TestContentIsNotEqualWhenTheFindingsComeInAnotherOrderOrAreMoreOrFewer(t *testing.T) {
	first := findingWith(t, nil)
	second := findingWith(t, func(fields *findingFields) { fields.fingerprint = otherFingerprint })

	assert.False(t, contentOf(t, evidence.SubtypeCodeQuality, first, second).Equal(contentOf(t, evidence.SubtypeCodeQuality, second, first)))
	assert.False(t, contentOf(t, evidence.SubtypeCodeQuality, first, second).Equal(contentOf(t, evidence.SubtypeCodeQuality, first)))
}

func TestContentIsNotEqualWhenTheSubtypeOrTheTypeDiffers(t *testing.T) {
	only := findingWith(t, nil)
	other, err := architecture.NewContent(nil)
	require.NoError(t, err)

	assert.False(t, contentOf(t, evidence.SubtypeCodeQuality, only).Equal(contentOf(t, evidence.SubtypeSAST, only)))
	assert.False(t, contentOf(t, evidence.SubtypeCodeQuality, only).Equal(other))
}
