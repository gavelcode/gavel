package finding_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
)

func mustFinding(t *testing.T, fingerprint string, line int) finding.Finding {
	t.Helper()
	fp, err := finding.NewFingerprintID(fingerprint)
	require.NoError(t, err)
	fnd, err := finding.NewFinding("golangci-lint", "varnamelen", finding.SeverityError, "a.go", line, "name too short", fp)
	require.NoError(t, err)
	return fnd
}

func mustContent(t *testing.T, findings ...finding.Finding) finding.Content {
	t.Helper()
	content, err := finding.NewContent(evidence.SubtypeCodeQuality, findings)
	require.NoError(t, err)
	return content
}

func TestContentMergeDeduplicatesByFingerprint(t *testing.T) {
	left := mustContent(t, mustFinding(t, "fp-dup", 10))
	right := mustContent(t, mustFinding(t, "fp-dup", 10))

	merged, err := left.Merge(right)

	require.NoError(t, err)
	fc, ok := merged.(finding.Content)
	require.True(t, ok)
	assert.Len(t, fc.Findings(), 1)
}

func TestContentMergeKeepsDistinctFindings(t *testing.T) {
	left := mustContent(t, mustFinding(t, "fp-a", 1))
	right := mustContent(t, mustFinding(t, "fp-b", 2))

	merged, err := left.Merge(right)

	require.NoError(t, err)
	fc, ok := merged.(finding.Content)
	require.True(t, ok)
	assert.Len(t, fc.Findings(), 2)
}

func TestNewContentKeepsTheFirstOfTheFindingsWithOneFingerprint(t *testing.T) {
	first := mustFinding(t, "fp-dup", 10)
	second := mustFinding(t, "fp-dup", 99)
	other := mustFinding(t, "fp-other", 5)

	content := mustContent(t, first, other, second)

	assert.Equal(t, []finding.Finding{first, other}, content.Findings())
}

func TestContentMergeIsTheConcatenationThroughNewContent(t *testing.T) {
	first := mustFinding(t, "fp-a", 1)
	repeated := mustFinding(t, "fp-b", 2)
	later := mustFinding(t, "fp-b", 20)
	last := mustFinding(t, "fp-c", 3)

	merged, err := mustContent(t, first, repeated).Merge(mustContent(t, later, last))

	require.NoError(t, err)
	assert.Equal(t, mustContent(t, first, repeated, later, last), merged)
	assert.Equal(t, []finding.Finding{first, repeated, last}, merged.(finding.Content).Findings())
}

func severeFinding(t *testing.T, fingerprint string, severity finding.Severity, message string) finding.Finding {
	t.Helper()
	fp, err := finding.NewFingerprintID(fingerprint)
	require.NoError(t, err)
	fnd, err := finding.NewFinding("tool", "rule", severity, "a.go", 1, message, fp)
	require.NoError(t, err)
	return fnd
}

func TestNewContentKeepsTheWorstSeverityOfOneFingerprint(t *testing.T) {
	tests := []struct {
		name  string
		first finding.Severity
		later finding.Severity
		want  finding.Severity
	}{
		{"a worse one later wins", finding.SeverityNote, finding.SeverityError, finding.SeverityError},
		{"a worse one first stays", finding.SeverityError, finding.SeverityNote, finding.SeverityError},
		{"warning loses to error", finding.SeverityWarning, finding.SeverityError, finding.SeverityError},
		{"note loses to warning", finding.SeverityWarning, finding.SeverityNote, finding.SeverityWarning},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			content := mustContent(t,
				severeFinding(t, "fp-1", test.first, "first"),
				severeFinding(t, "fp-1", test.later, "later"),
			)

			kept := content.Findings()

			require.Len(t, kept, 1)
			assert.Equal(t, test.want, kept[0].Severity())
		})
	}
}

func TestNewContentKeepsTheFirstOfTwoFindingsWithTheSameSeverity(t *testing.T) {
	content := mustContent(t,
		severeFinding(t, "fp-1", finding.SeverityWarning, "first"),
		severeFinding(t, "fp-1", finding.SeverityWarning, "later"),
	)

	kept := content.Findings()

	require.Len(t, kept, 1)
	assert.Equal(t, "first", kept[0].Message())
}

func TestContentMergeKeepsTheWorstSeverityOfOneFingerprint(t *testing.T) {
	left := mustContent(t, severeFinding(t, "fp-1", finding.SeverityNote, "left"))
	right := mustContent(t, severeFinding(t, "fp-1", finding.SeverityError, "right"))

	merged, err := left.Merge(right)

	require.NoError(t, err)
	kept := merged.(finding.Content).Findings()
	require.Len(t, kept, 1)
	assert.Equal(t, finding.SeverityError, kept[0].Severity())
}
