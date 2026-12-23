package parsefindings_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/parsefindings"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
)

func TestHandlerExecuteSuccessfulIngest(t *testing.T) {
	parser := &fakeParser{parsed: []parsefindings.Parsed{validParsed(t)}}
	handler := parsefindings.NewHandler(map[string]parsefindings.Parser{"sarif": parser})

	query := mustQuery(t, []byte("{}"), "sarif", "spotbugs", evidence.SubtypeCodeQuality.String())
	result, err := handler.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, 1, parser.calls)
	assert.Equal(t, evidence.SubtypeCodeQuality.String(), result.Evidence.Subtype)
	assert.Equal(t, "spotbugs", result.Evidence.Source)

	require.Len(t, result.Evidence.Findings, 1)
	assert.Equal(t, "rule1", result.Evidence.Findings[0].RuleID)
	assert.Equal(t, "spotbugs", result.Evidence.Findings[0].Tool)
}

func TestHandlerExecuteUnknownFormat(t *testing.T) {
	parser := &fakeParser{parsed: nil}
	handler := parsefindings.NewHandler(map[string]parsefindings.Parser{"sarif": parser})

	query := mustQuery(t, []byte("{}"), "spotbugs-xml", "spotbugs", evidence.SubtypeCodeQuality.String())
	_, err := handler.Execute(context.Background(), query)

	require.Error(t, err)
	require.ErrorIs(t, err, parsefindings.ErrUnknownFormat)
	assert.Equal(t, 0, parser.calls)
}

func TestHandlerExecuteParserError(t *testing.T) {
	boom := errors.New("boom")
	parser := &fakeParser{err: boom}
	handler := parsefindings.NewHandler(map[string]parsefindings.Parser{"sarif": parser})

	query := mustQuery(t, []byte("{}"), "sarif", "spotbugs", evidence.SubtypeCodeQuality.String())
	_, err := handler.Execute(context.Background(), query)

	require.Error(t, err)
	require.ErrorIs(t, err, parsefindings.ErrParseFailed)
	require.ErrorIs(t, err, boom)
}

func TestHandlerExecuteEmptyFindingsListProducesValidEvidence(t *testing.T) {
	parser := &fakeParser{parsed: nil}
	handler := parsefindings.NewHandler(map[string]parsefindings.Parser{"sarif": parser})

	query := mustQuery(t, []byte("{}"), "sarif", "spotbugs", evidence.SubtypeCodeQuality.String())
	result, err := handler.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Empty(t, result.Evidence.Findings)
}

func TestHandlerExecuteDispatchesByFormat(t *testing.T) {
	sarifParser := &fakeParser{parsed: []parsefindings.Parsed{validParsed(t)}}
	xmlParser := &fakeParser{parsed: nil}
	handler := parsefindings.NewHandler(map[string]parsefindings.Parser{
		"sarif":        sarifParser,
		"spotbugs-xml": xmlParser,
	})

	query := mustQuery(t, []byte("{}"), "sarif", "spotbugs", evidence.SubtypeCodeQuality.String())
	_, err := handler.Execute(context.Background(), query)
	require.NoError(t, err)

	assert.Equal(t, 1, sarifParser.calls)
	assert.Equal(t, 0, xmlParser.calls)
}

func TestNewHandlerRejectsEmptyParsers(t *testing.T) {
	assert.Panics(t, func() {
		parsefindings.NewHandler(nil)
	})
	assert.Panics(t, func() {
		parsefindings.NewHandler(map[string]parsefindings.Parser{})
	})
}

func mustQuery(t *testing.T, data []byte, format, source, subtype string) parsefindings.Query {
	t.Helper()
	query, err := parsefindings.NewQuery(data, format, source, subtype)
	require.NoError(t, err)
	return query
}

func validParsed(t *testing.T) parsefindings.Parsed {
	t.Helper()
	fingerprint, err := finding.NewFingerprintID("deadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeef")
	require.NoError(t, err)
	return parsefindings.Parsed{
		RuleID:        "rule1",
		Severity:      finding.SeverityError,
		FilePath:      "file.go",
		Line:          10,
		Message:       "issue",
		FingerprintID: fingerprint,
	}
}

func TestHandlerExecuteBridgeProvenanceMarksFindingsAndNamespacesFingerprints(t *testing.T) {
	parser := &fakeParser{parsed: []parsefindings.Parsed{validParsed(t)}}
	handler := parsefindings.NewHandler(map[string]parsefindings.Parser{"sarif": parser})
	catalogCmd := mustQuery(t, []byte("{}"), "sarif", "shellcheck", evidence.SubtypeCodeQuality.String())
	bridgeCmd := mustQuery(t, []byte("{}"), "sarif", "shellcheck", evidence.SubtypeCodeQuality.String()).
		WithProvenance(evidence.ProvenanceBridge)

	catalogResult, err := handler.Execute(context.Background(), catalogCmd)
	require.NoError(t, err)
	bridgeResult, err := handler.Execute(context.Background(), bridgeCmd)
	require.NoError(t, err)

	require.Len(t, bridgeResult.Evidence.Findings, 1)
	assert.Equal(t, "bridge", bridgeResult.Evidence.Findings[0].Provenance)
	assert.Equal(t, "catalog", catalogResult.Evidence.Findings[0].Provenance)
	assert.Equal(t, "shellcheck", bridgeResult.Evidence.Findings[0].Tool)
	assert.NotEqual(t, catalogResult.Evidence.Findings[0].FingerprintID, bridgeResult.Evidence.Findings[0].FingerprintID,
		"a bridge can never collide with a catalog tool's fingerprints")
	assert.Contains(t, bridgeResult.Evidence.Findings[0].FingerprintID, "bridge/shellcheck/")
}
