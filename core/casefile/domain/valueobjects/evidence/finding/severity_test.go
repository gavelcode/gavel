package finding_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
)

func TestNewSeverity(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected finding.Severity
	}{
		{name: "error", input: "error", expected: finding.SeverityError},
		{name: "warning", input: "warning", expected: finding.SeverityWarning},
		{name: "note", input: "note", expected: finding.SeverityNote},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			got, err := finding.NewSeverity(tcase.input)

			require.NoError(t, err)
			assert.Equal(t, tcase.expected, got)
		})
	}
}

func TestNewSeverityInvalidValue(t *testing.T) {
	_, err := finding.NewSeverity("critical")

	require.Error(t, err)
	require.ErrorIs(t, err, finding.ErrInvalidSeverity)
	require.ErrorContains(t, err, "error, warning, note")
}

func TestSeverityIsZeroOnlyWhenNoneWasChosen(t *testing.T) {
	assert.True(t, finding.Severity{}.IsZero())
	assert.False(t, finding.SeverityNote.IsZero())
}

func TestSeverityString(t *testing.T) {
	tests := []struct {
		name     string
		severity finding.Severity
		expected string
	}{
		{name: "error", severity: finding.SeverityError, expected: "error"},
		{name: "warning", severity: finding.SeverityWarning, expected: "warning"},
		{name: "note", severity: finding.SeverityNote, expected: "note"},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			assert.Equal(t, tcase.expected, tcase.severity.String())
		})
	}
}

func TestSeverityEquality(t *testing.T) {
	severity, err := finding.NewSeverity("error")
	require.NoError(t, err)

	sameSeverity, err := finding.NewSeverity("error")
	require.NoError(t, err)

	assert.Equal(t, severity, sameSeverity)
}

func TestSeverityEqual(t *testing.T) {
	assert.True(t, finding.SeverityError.Equal(finding.SeverityError))
	assert.False(t, finding.SeverityError.Equal(finding.SeverityWarning))
	assert.False(t, finding.SeverityWarning.Equal(finding.Severity{}))
}

func TestSeverityIsWorseThan(t *testing.T) {
	tests := []struct {
		name  string
		left  finding.Severity
		right finding.Severity
		want  bool
	}{
		{"error is worse than warning", finding.SeverityError, finding.SeverityWarning, true},
		{"error is worse than note", finding.SeverityError, finding.SeverityNote, true},
		{"warning is worse than note", finding.SeverityWarning, finding.SeverityNote, true},
		{"warning is not worse than error", finding.SeverityWarning, finding.SeverityError, false},
		{"note is not worse than warning", finding.SeverityNote, finding.SeverityWarning, false},
		{"a severity is not worse than itself", finding.SeverityError, finding.SeverityError, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, test.left.IsWorseThan(test.right))
		})
	}
}

func TestSeveritiesAreListedWorstFirst(t *testing.T) {
	assert.Equal(t, []finding.Severity{finding.SeverityError, finding.SeverityWarning, finding.SeverityNote}, finding.SeveritiesWorstFirst())
}

func TestTheListOfSeveritiesIsACopy(t *testing.T) {
	listed := finding.SeveritiesWorstFirst()
	listed[0] = finding.SeverityNote

	assert.Equal(t, finding.SeverityError, finding.SeveritiesWorstFirst()[0])
}
