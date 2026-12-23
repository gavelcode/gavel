package parsefindings

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
)

type stubParser struct {
	result []Parsed
	err    error
}

func (s *stubParser) Parse(_ context.Context, _ []byte) ([]Parsed, error) {
	return s.result, s.err
}

func TestExecuteToDomainFindingsError(t *testing.T) {
	fpID := mustFingerprint(t, "fp-1")
	handler := &Handler{
		parsers: map[string]Parser{
			"sarif": &stubParser{result: []Parsed{{
				RuleID: "", Severity: finding.SeverityWarning, FilePath: "f.go", Line: 1, Message: "m", FingerprintID: fpID,
			}}},
		},
		now: func() time.Time { return time.Now().UTC() },
	}

	query := Query{data: []byte("x"), format: "sarif", source: "test", subtype: evidence.SubtypeCodeQuality}

	_, err := handler.Execute(context.Background(), query)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "build findings")
}

func TestExecuteNewContentError(t *testing.T) {
	sev := mustSeverity(t, "warning")
	fpID := mustFingerprint(t, "fp-1")
	handler := &Handler{
		parsers: map[string]Parser{
			"sarif": &stubParser{result: []Parsed{{
				RuleID: "r", Severity: sev, FilePath: "f.go", Line: 1, Message: "m", FingerprintID: fpID,
			}}},
		},
		now: func() time.Time { return time.Now().UTC() },
	}

	query := Query{data: []byte("x"), format: "sarif", source: "test", subtype: evidence.SubtypeCoverage}

	_, err := handler.Execute(context.Background(), query)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "build findings content")
}

func TestExecuteNewEvidenceError(t *testing.T) {
	sev := mustSeverity(t, "warning")
	fpID := mustFingerprint(t, "fp-1")
	handler := &Handler{
		parsers: map[string]Parser{
			"sarif": &stubParser{result: []Parsed{{
				RuleID: "r", Severity: sev, FilePath: "f.go", Line: 1, Message: "m", FingerprintID: fpID,
			}}},
		},
		now: func() time.Time { return time.Time{} },
	}

	query := Query{data: []byte("x"), format: "sarif", source: "test", subtype: evidence.SubtypeCodeQuality}

	_, err := handler.Execute(context.Background(), query)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "build evidence")
}

func mustFingerprint(t *testing.T, value string) finding.FingerprintID {
	t.Helper()
	fingerprint, err := finding.NewFingerprintID(value)
	require.NoError(t, err)
	return fingerprint
}

func mustSeverity(t *testing.T, value string) finding.Severity {
	t.Helper()
	severity, err := finding.NewSeverity(value)
	require.NoError(t, err)
	return severity
}
