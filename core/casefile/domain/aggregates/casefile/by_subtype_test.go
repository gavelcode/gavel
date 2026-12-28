package casefile_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/casefiletest"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
)

func addFindings(t *testing.T, caseF *casefileagg.CaseFile, subtype evidence.Subtype, source string, fingerprints ...string) {
	t.Helper()
	findings := make([]finding.Finding, 0, len(fingerprints))
	for _, fingerprint := range fingerprints {
		findings = append(findings, mustFinding(t, source, "rule", finding.SeverityError, "a.go", 1, "message", mustFingerprintID(t, fingerprint)))
	}
	content, err := finding.NewContent(subtype, findings)
	require.NoError(t, err)
	held, err := casefileagg.NewEvidence(subtype, casefiletest.Source(t, source), content, testTime)
	require.NoError(t, err)
	require.NoError(t, caseF.AddEvidence(held, testTime))
}

func standingBySubtype(filed map[evidence.Subtype][]string) standing.Standing {
	return standing.New(casefiletest.FindingsOf(filed), standing.UnknownViolations(), standing.Unmeasured())
}

func TestObservedFilesTheFingerprintsBySubtypeAndKnowsTheEmptyOnes(t *testing.T) {
	caseF := mustNewCaseFile(t)
	addFindings(t, caseF, evidence.SubtypeCodeQuality, "pmd", "q1")
	addFindings(t, caseF, evidence.SubtypeSAST, "semgrep")

	observed, err := caseF.Observed()

	require.NoError(t, err)
	assert.Equal(t, map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: nil}, observed.Findings().BySubtype())
}

func TestARunOfOneSubtypeLeavesTheOthersOfTheBaselineAlone(t *testing.T) {
	baseline := standingBySubtype(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: {"s1"}})
	onlyQuality := mustNewCaseFile(t)
	addFindings(t, onlyQuality, evidence.SubtypeCodeQuality, "pmd", "q1")
	observed, err := onlyQuality.Observed()
	require.NoError(t, err)

	afterwards := observed.KeepingUnknownOf(baseline)

	assert.Equal(t, map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: {"s1"}}, afterwards.Findings().BySubtype())
	both := mustNewCaseFile(t)
	addFindings(t, both, evidence.SubtypeCodeQuality, "pmd", "q1")
	addFindings(t, both, evidence.SubtypeSAST, "semgrep", "s1")
	compared, err := both.ComparedWith(afterwards, comparedWith(afterwards))
	require.NoError(t, err)
	assert.Zero(t, compared.Fingerprints().NewCount())
	assert.Equal(t, 2, compared.Fingerprints().ExistingCount())
}

func TestARunOfOneSubtypeResolvesNothingOfTheOthers(t *testing.T) {
	reference := standingBySubtype(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: {"s1"}})
	caseF := mustNewCaseFile(t)
	addFindings(t, caseF, evidence.SubtypeCodeQuality, "pmd")

	compared, err := caseF.ComparedWith(reference, comparedWith(reference))

	require.NoError(t, err)
	assert.Equal(t, 1, compared.Resolved(evidence.SubtypeCodeQuality))
	assert.Zero(t, compared.Resolved(evidence.SubtypeSAST))
	assert.Equal(t, 1, compared.Fingerprints().ResolvedCount())
}

func TestWhatDisappearedFromAnotherSubtypeDoesNotMeetMinResolved(t *testing.T) {
	reference := standingBySubtype(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: {"s1"}})
	caseF := mustNewCaseFile(t)
	addFindings(t, caseF, evidence.SubtypeCodeQuality, "pmd", "q1")
	addFindings(t, caseF, evidence.SubtypeSAST, "semgrep")
	tolerance, err := qualitygate.NewCountBySeverity(10, 10, 10)
	require.NoError(t, err)
	gate := gateOf(t, ruleOf(t, evidence.SubtypeCodeQuality, tolerance, qualitygate.WithMinResolved(1)))

	verdictOf, compared, err := caseF.Judge(gate, comparedWith(reference), testTime)

	require.NoError(t, err)
	ruling := rulingFor(verdictOf, evidence.SubtypeCodeQuality)
	assert.False(t, ruling.Passed())
	assert.Equal(t, "resolved 0 (min 1)", ruling.Detail())
	require.NotNil(t, compared)
	assert.Equal(t, 1, compared.Resolved(evidence.SubtypeSAST))
	assert.Equal(t, 1, compared.Fingerprints().ResolvedCount())
}

func TestAFindingTheToolFilesUnderAnotherSubtypeIsNotNew(t *testing.T) {
	reference := standingBySubtype(map[evidence.Subtype][]string{evidence.SubtypeSAST: {"moved"}})
	caseF := mustNewCaseFile(t)
	addFindings(t, caseF, evidence.SubtypeCodeQuality, "pmd", "moved")

	compared, err := caseF.ComparedWith(reference, comparedWith(reference))

	require.NoError(t, err)
	assert.Zero(t, compared.Fingerprints().NewCount())
	assert.Zero(t, compared.Resolved(evidence.SubtypeSAST))
	assert.Zero(t, compared.Resolved(evidence.SubtypeCodeQuality))
}

func TestAFindingSeenUnderTwoSubtypesIsFiledUnderTheSmallestSubtypeWhateverTheOrder(t *testing.T) {
	for name, order := range map[string][]evidence.Subtype{
		"sast first":    {evidence.SubtypeSAST, evidence.SubtypeCodeQuality},
		"quality first": {evidence.SubtypeCodeQuality, evidence.SubtypeSAST},
	} {
		t.Run(name, func(t *testing.T) {
			caseF := mustNewCaseFile(t)
			for _, subtype := range order {
				if subtype == evidence.SubtypeSAST {
					addFindings(t, caseF, subtype, "semgrep", "shared")
					continue
				}
				addFindings(t, caseF, subtype, "pmd", "shared", "q1")
			}

			observed, err := caseF.Observed()

			require.NoError(t, err)
			assert.Equal(t, map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1", "shared"}, evidence.SubtypeSAST: nil}, observed.Findings().BySubtype())
		})
	}
}

func TestOverPartOfTheProjectResolvesNothingOfAnySubtype(t *testing.T) {
	reference := standingBySubtype(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: {"s1"}})
	caseF := mustNewCaseFile(t)
	addFindings(t, caseF, evidence.SubtypeCodeQuality, "pmd")
	addFindings(t, caseF, evidence.SubtypeSAST, "semgrep")

	compared, err := caseF.ComparedWith(reference, comparedWith(reference).OverPartOfTheProject())

	require.NoError(t, err)
	assert.Zero(t, compared.Resolved(evidence.SubtypeCodeQuality))
	assert.Zero(t, compared.Resolved(evidence.SubtypeSAST))
}
