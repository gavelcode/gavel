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
	return parsefindings.Parsed{
		Driver:   "spotbugs",
		RuleID:   "rule1",
		Severity: finding.SeverityError,
		FilePath: "file.go",
		Line:     10,
		Message:  "issue",
		LineText: "return nil",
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

func TestHandlerExecuteAsksTheDomainForTheIdentityOfEachFinding(t *testing.T) {
	parsed := validParsed(t)
	parser := &fakeParser{parsed: []parsefindings.Parsed{parsed}}
	handler := parsefindings.NewHandler(map[string]parsefindings.Parser{"sarif": parser})

	result, err := handler.Execute(context.Background(), mustQuery(t, []byte("{}"), "sarif", "spotbugs", evidence.SubtypeCodeQuality.String()))

	require.NoError(t, err)
	want := finding.IdentityOf("spotbugs", "rule1", "file.go", finding.PlaceOf(10, "return nil", ""))
	assert.Equal(t, want.Value(), result.Evidence.Findings[0].FingerprintID)
}

func TestHandlerExecuteKeepsTwoFilesApartWhenTheToolFingerprintsTheSameText(t *testing.T) {
	first := validParsed(t)
	first.ToolFingerprint = "same-line"
	second := first
	second.FilePath = "other.go"
	parser := &fakeParser{parsed: []parsefindings.Parsed{first, second}}
	handler := parsefindings.NewHandler(map[string]parsefindings.Parser{"sarif": parser})

	result, err := handler.Execute(context.Background(), mustQuery(t, []byte("{}"), "sarif", "spotbugs", evidence.SubtypeCodeQuality.String()))

	require.NoError(t, err)
	require.Len(t, result.Evidence.Findings, 2)
	assert.NotEqual(t, result.Evidence.Findings[0].FingerprintID, result.Evidence.Findings[1].FingerprintID)
}

func TestHandlerExecuteNumbersTheRepetitionsOfAnIdentityInTheReport(t *testing.T) {
	parsed := validParsed(t)
	onAnotherLine := parsed
	onAnotherLine.Line = 11
	parser := &fakeParser{parsed: []parsefindings.Parsed{parsed, onAnotherLine}}
	handler := parsefindings.NewHandler(map[string]parsefindings.Parser{"sarif": parser})

	result, err := handler.Execute(context.Background(), mustQuery(t, []byte("{}"), "sarif", "spotbugs", evidence.SubtypeCodeQuality.String()))

	require.NoError(t, err)
	require.Len(t, result.Evidence.Findings, 2)
	identity := finding.IdentityOf("spotbugs", "rule1", "file.go", finding.PlaceOf(10, "return nil", "")).Value()
	assert.Equal(t, identity, result.Evidence.Findings[0].FingerprintID)
	assert.Equal(t, identity+":1", result.Evidence.Findings[1].FingerprintID)
}

func TestHandlerExecuteScopesTheNumberedIdentityOfABridge(t *testing.T) {
	parsed := validParsed(t)
	onAnotherLine := parsed
	onAnotherLine.Line = 11
	parser := &fakeParser{parsed: []parsefindings.Parsed{parsed, onAnotherLine}}
	handler := parsefindings.NewHandler(map[string]parsefindings.Parser{"sarif": parser})
	bridgeQuery := mustQuery(t, []byte("{}"), "sarif", "spotbugs", evidence.SubtypeCodeQuality.String()).WithProvenance(evidence.ProvenanceBridge)

	result, err := handler.Execute(context.Background(), bridgeQuery)

	require.NoError(t, err)
	identity := finding.IdentityOf("spotbugs", "rule1", "file.go", finding.PlaceOf(10, "return nil", "")).Value()
	assert.Equal(t, "bridge/spotbugs/"+identity, result.Evidence.Findings[0].FingerprintID)
	assert.Equal(t, "bridge/spotbugs/"+identity+":1", result.Evidence.Findings[1].FingerprintID)
}

func TestHandlerExecuteCountsOnceWhatOneToolReportsWithTwoSeverities(t *testing.T) {
	warning := validParsed(t)
	warning.Severity = finding.SeverityWarning
	warning.Column = 4
	failure := warning
	failure.Severity = finding.SeverityError
	parser := &fakeParser{parsed: []parsefindings.Parsed{warning, failure}}
	handler := parsefindings.NewHandler(map[string]parsefindings.Parser{"sarif": parser})

	result, err := handler.Execute(context.Background(), mustQuery(t, []byte("{}"), "sarif", "spotbugs", evidence.SubtypeCodeQuality.String()))

	require.NoError(t, err)
	require.Len(t, result.Evidence.Findings, 1)
	assert.Equal(t, "error", result.Evidence.Findings[0].Severity)
}

func TestHandlerExecuteKeepsTheFingerprintsOfWhatIsNotARepetition(t *testing.T) {
	first := validParsed(t)
	otherColumn := first
	otherColumn.Column = 9
	parser := &fakeParser{parsed: []parsefindings.Parsed{first, otherColumn}}
	handler := parsefindings.NewHandler(map[string]parsefindings.Parser{"sarif": parser})

	result, err := handler.Execute(context.Background(), mustQuery(t, []byte("{}"), "sarif", "spotbugs", evidence.SubtypeCodeQuality.String()))

	require.NoError(t, err)
	require.Len(t, result.Evidence.Findings, 2)
	identity := finding.IdentityOf("spotbugs", "rule1", "file.go", finding.PlaceOf(10, "return nil", "")).Value()
	assert.Equal(t, identity, result.Evidence.Findings[0].FingerprintID)
	assert.Equal(t, identity+":1", result.Evidence.Findings[1].FingerprintID)
}
