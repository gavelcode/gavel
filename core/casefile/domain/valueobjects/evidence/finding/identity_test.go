package finding_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
)

func TestAFindingTheToolDoesNotFingerprintIsIdentifiedByItsLineText(t *testing.T) {
	identity := finding.IdentityOf("lint", "mnd", "file.go", finding.PlaceOf(10, "x := 42", ""))

	assert.Equal(t, "d72df3c44408fd78093453726339ef95", identity.Value())
}

func TestAFindingWithoutLineTextIsIdentifiedByItsLineNumber(t *testing.T) {
	identity := finding.IdentityOf("lint", "mnd", "file.go", finding.PlaceOf(10, "", ""))

	assert.Equal(t, "9d8a10c6b993dbef7b072e9c44bafe68", identity.Value())
}

func TestTheFingerprintOfTheToolReplacesTheLineText(t *testing.T) {
	identity := finding.IdentityOf("lint", "mnd", "file.go", finding.PlaceOf(10, "x := 42", "abc123"))

	assert.Equal(t, "50d32e25b7dc3f110f77a62dc8758391", identity.Value())
}

func TestTheFingerprintOfTheToolDoesNotMergeTwoFiles(t *testing.T) {
	first := finding.IdentityOf("lint", "mnd", "file.go", finding.PlaceOf(10, "", "abc123"))
	second := finding.IdentityOf("lint", "mnd", "other.go", finding.PlaceOf(10, "", "abc123"))

	assert.Equal(t, "50d32e25b7dc3f110f77a62dc8758391", first.Value())
	assert.Equal(t, "1df761f4f8fe61b3656969a2b72091ae", second.Value())
}

func TestTheSameFindingMovedToAnotherLineKeepsItsIdentityWhenTheTextIsKnown(t *testing.T) {
	before := finding.IdentityOf("lint", "mnd", "file.go", finding.PlaceOf(10, "x := 42", ""))
	after := finding.IdentityOf("lint", "mnd", "file.go", finding.PlaceOf(20, "x := 42", ""))

	assert.True(t, before.Equal(after))
}

func TestNumberedLeavesDistinctIdentitiesAsTheyAre(t *testing.T) {
	first := finding.IdentityOf("lint", "a", "f.go", finding.PlaceOf(1, "", ""))
	second := finding.IdentityOf("lint", "b", "f.go", finding.PlaceOf(1, "", ""))

	numbered := finding.Numbered([]finding.FingerprintID{first, second})

	assert.Equal(t, []finding.FingerprintID{first, second}, numbered)
}

func TestNumberedSuffixesTheNthRepetitionOfAnIdentity(t *testing.T) {
	repeated := finding.IdentityOf("lint", "mnd", "file.go", finding.PlaceOf(10, "", ""))

	numbered := finding.Numbered([]finding.FingerprintID{repeated, repeated, repeated})

	assert.Equal(t, "9d8a10c6b993dbef7b072e9c44bafe68", numbered[0].Value())
	assert.Equal(t, "9d8a10c6b993dbef7b072e9c44bafe68:1", numbered[1].Value())
	assert.Equal(t, "9d8a10c6b993dbef7b072e9c44bafe68:2", numbered[2].Value())
}

func TestNumberedCountsEachIdentityOnItsOwn(t *testing.T) {
	first := finding.IdentityOf("lint", "a", "f.go", finding.PlaceOf(1, "", ""))
	second := finding.IdentityOf("lint", "b", "f.go", finding.PlaceOf(1, "", ""))

	numbered := finding.Numbered([]finding.FingerprintID{first, second, first, second})

	assert.Equal(t, first.Value()+":1", numbered[2].Value())
	assert.Equal(t, second.Value()+":1", numbered[3].Value())
}

func TestTheIdentityOfAFindingOfABridgeIsScopedByItsTool(t *testing.T) {
	identity := finding.IdentityOf("lint", "mnd", "file.go", finding.PlaceOf(10, "x := 42", ""))

	scoped, err := finding.BridgeIdentityOf("shellcheck", identity)

	require.NoError(t, err)
	assert.Equal(t, "bridge/shellcheck/d72df3c44408fd78093453726339ef95", scoped.Value())
}

func TestTwoToolsOfBridgesNeverShareTheIdentityOfAFinding(t *testing.T) {
	identity := finding.IdentityOf("lint", "mnd", "file.go", finding.PlaceOf(10, "", ""))

	first, err := finding.BridgeIdentityOf("shellcheck", identity)
	require.NoError(t, err)
	second, err := finding.BridgeIdentityOf("spotbugs", identity)
	require.NoError(t, err)

	assert.NotEqual(t, first, second)
}

func reportedAt(tool, rule, file string, line, column int, message string, severity finding.Severity, toolFingerprint string) finding.Reported {
	return finding.ReportedBy(tool, rule, file, finding.PlaceOf(line, "x := 42", toolFingerprint), column, message, severity)
}

func reported(severity finding.Severity, column int, message, toolFingerprint string) finding.Reported {
	return reportedAt("lint", "mnd", "file.go", 10, column, message, severity, toolFingerprint)
}

func TestTheSameFindingReportedWithTwoSeveritiesIsOneWithTheWorst(t *testing.T) {
	warning := reported(finding.SeverityWarning, 3, "magic number", "")
	failure := reported(finding.SeverityError, 3, "magic number", "")

	assert.Equal(t, []finding.Reported{failure}, finding.Collapse([]finding.Reported{warning, failure}))
	assert.Equal(t, []finding.Reported{failure}, finding.Collapse([]finding.Reported{failure, warning}))
}

func TestTheSameFindingReportedThreeTimesIsOneWithTheWorst(t *testing.T) {
	note := reported(finding.SeverityNote, 3, "magic number", "")
	warning := reported(finding.SeverityWarning, 3, "magic number", "")
	failure := reported(finding.SeverityError, 3, "magic number", "")

	assert.Equal(t, []finding.Reported{failure}, finding.Collapse([]finding.Reported{note, warning, failure}))
}

func TestTheSameFindingReportedTwiceWithTheSameSeverityIsOne(t *testing.T) {
	warning := reported(finding.SeverityWarning, 3, "magic number", "")

	assert.Equal(t, []finding.Reported{warning}, finding.Collapse([]finding.Reported{warning, warning}))
}

func TestFindingsOfAnotherColumnOrMessageStayApart(t *testing.T) {
	first := reported(finding.SeverityWarning, 3, "magic number", "")
	otherColumn := reported(finding.SeverityWarning, 9, "magic number", "")
	otherMessage := reported(finding.SeverityWarning, 3, "another message", "")

	all := []finding.Reported{first, otherColumn, otherMessage}
	assert.Equal(t, all, finding.Collapse(all))
}

func TestFindingsOfAnotherLineStayApart(t *testing.T) {
	first := reported(finding.SeverityWarning, 3, "magic number", "")
	elsewhere := reportedAt("lint", "mnd", "file.go", 11, 3, "magic number", finding.SeverityWarning, "")

	all := []finding.Reported{first, elsewhere}
	assert.Equal(t, all, finding.Collapse(all))
}

func TestFindingsOfAnotherRuleToolOrFileStayApart(t *testing.T) {
	first := reported(finding.SeverityWarning, 3, "magic number", "")
	otherRule := reportedAt("lint", "gosec", "file.go", 10, 3, "magic number", finding.SeverityWarning, "")
	otherTool := reportedAt("vet", "mnd", "file.go", 10, 3, "magic number", finding.SeverityWarning, "")
	otherFile := reportedAt("lint", "mnd", "other.go", 10, 3, "magic number", finding.SeverityWarning, "")

	all := []finding.Reported{first, otherRule, otherTool, otherFile}
	assert.Equal(t, all, finding.Collapse(all))
}

func TestTwoResultsWithTheFingerprintOfTheToolAndTheSamePlaceAreOne(t *testing.T) {
	warning := reported(finding.SeverityWarning, 3, "as a warning", "abc123")
	failure := reported(finding.SeverityError, 3, "as an error", "abc123")

	assert.Equal(t, []finding.Reported{failure}, finding.Collapse([]finding.Reported{warning, failure}))
}

func TestTwoResultsWithTheFingerprintOfTheToolInAnotherPlaceStayApart(t *testing.T) {
	first := reported(finding.SeverityWarning, 3, "magic number", "abc123")
	otherColumn := reported(finding.SeverityWarning, 9, "magic number", "abc123")
	otherLine := reportedAt("lint", "mnd", "file.go", 11, 3, "magic number", finding.SeverityWarning, "abc123")

	all := []finding.Reported{first, otherColumn, otherLine}
	assert.Equal(t, all, finding.Collapse(all))
}

func TestCollapseKeepsTheOrderOfTheFirstReport(t *testing.T) {
	first := reported(finding.SeverityNote, 3, "first", "")
	second := reported(finding.SeverityWarning, 3, "second", "")
	firstWorse := reported(finding.SeverityError, 3, "first", "")

	assert.Equal(t, []finding.Reported{firstWorse, second}, finding.Collapse([]finding.Reported{first, second, firstWorse}))
}

func TestWhatIsNotARepetitionKeepsItsIdentity(t *testing.T) {
	first := reported(finding.SeverityWarning, 3, "magic number", "")
	second := reported(finding.SeverityWarning, 9, "magic number", "")

	collapsed := finding.Collapse([]finding.Reported{first, second})
	numbered := finding.Numbered([]finding.FingerprintID{collapsed[0].Identity(), collapsed[1].Identity()})

	assert.Equal(t, "d72df3c44408fd78093453726339ef95", numbered[0].Value())
	assert.Equal(t, "d72df3c44408fd78093453726339ef95:1", numbered[1].Value())
}
