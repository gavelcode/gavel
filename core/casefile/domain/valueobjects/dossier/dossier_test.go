package dossier_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/comparison"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/dossier"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/toolexecution"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
)

func found(t *testing.T, fingerprint string) finding.Finding {
	t.Helper()
	id, err := finding.NewFingerprintID(fingerprint)
	require.NoError(t, err)
	made, err := finding.NewFinding("tool", "rule", finding.SeverityWarning, "f.go", 1, "msg", id)
	require.NoError(t, err)
	return made
}

func findingsEvidence(t *testing.T, subtype evidence.Subtype, fingerprints ...string) evidence.Content {
	t.Helper()
	findings := make([]finding.Finding, 0, len(fingerprints))
	for _, fingerprint := range fingerprints {
		findings = append(findings, found(t, fingerprint))
	}
	content, err := finding.NewContent(subtype, findings)
	require.NoError(t, err)
	return content
}

func coverageEvidence(t *testing.T, total, covered int) evidence.Content {
	t.Helper()
	content, err := coverage.NewContent(total, covered, nil)
	require.NoError(t, err)
	return content
}

func violationsEvidence(t *testing.T, rules ...string) evidence.Content {
	t.Helper()
	violations := make([]architecture.Violation, 0, len(rules))
	for _, rule := range rules {
		violation, err := architecture.NewViolation(rule, "src", "dst", "message")
		require.NoError(t, err)
		violations = append(violations, violation)
	}
	content, err := architecture.NewContent(violations)
	require.NoError(t, err)
	return content
}

func failureEvidence(t *testing.T, tool string) evidence.Content {
	t.Helper()
	failure, err := toolexecution.NewFailure(tool, "crashed")
	require.NoError(t, err)
	content, err := toolexecution.NewContent([]toolexecution.Failure{failure})
	require.NoError(t, err)
	return content
}

func ofEvidences(t *testing.T, held ...evidence.Content) dossier.Dossier {
	t.Helper()
	made, err := dossier.Of(held)
	require.NoError(t, err)
	return made
}

func TestOfMergesTheEvidenceOfTheSameSubtype(t *testing.T) {
	made := ofEvidences(t,
		findingsEvidence(t, evidence.SubtypeCodeQuality, "a", "b"),
		findingsEvidence(t, evidence.SubtypeCodeQuality, "c"),
	)

	content, present := made.Content(evidence.SubtypeCodeQuality)

	require.True(t, present)
	assert.Len(t, content.(finding.Content).Findings(), 3)
	_, present = made.Content(evidence.SubtypeCoverage)
	assert.False(t, present)
}

func TestOfOfNothingHasNoContentAndNoFindings(t *testing.T) {
	made := ofEvidences(t)

	_, present := made.Content(evidence.SubtypeCodeQuality)

	assert.False(t, present)
	assert.Empty(t, made.Findings())
}

func TestFindingsAreDistinctAcrossEvidenceOfAnySubtype(t *testing.T) {
	made := ofEvidences(t,
		findingsEvidence(t, evidence.SubtypeCodeQuality, "a", "b"),
		findingsEvidence(t, evidence.SubtypeSecrets, "b", "c"),
	)

	fingerprints := make([]string, 0, 3)
	for _, held := range made.Findings() {
		fingerprints = append(fingerprints, held.ID().Value())
	}

	assert.Equal(t, []string{"a", "b", "c"}, fingerprints)
}

func TestStandingHasACoverageOnlyWhenTheEvidenceMeasuredSomeLine(t *testing.T) {
	nothing, err := ofEvidences(t, coverageEvidence(t, 0, 0)).Standing()
	require.NoError(t, err)
	something, err := ofEvidences(t, coverageEvidence(t, 10, 0)).Standing()
	require.NoError(t, err)

	assert.False(t, nothing.Coverage().IsMeasured())
	assert.True(t, something.Coverage().IsMeasured())
}

func TestStandingKnowsTheFindingsOnlyWhenSomeEvidenceSubmittedThem(t *testing.T) {
	without, err := ofEvidences(t, coverageEvidence(t, 10, 5)).Standing()
	require.NoError(t, err)
	empty, err := ofEvidences(t, findingsEvidence(t, evidence.SubtypeCodeQuality)).Standing()
	require.NoError(t, err)
	listed, err := ofEvidences(t, findingsEvidence(t, evidence.SubtypeCodeQuality, "a", "b")).Standing()
	require.NoError(t, err)

	assert.False(t, without.Findings().IsKnown())
	assert.True(t, empty.Findings().IsKnown())
	assert.Empty(t, empty.Fingerprints())
	assert.Equal(t, []string{"a", "b"}, listed.Fingerprints())
}

func TestStandingFilesTheFingerprintsBySubtypeAndKnowsTheSubtypesSubmittedWithoutFindings(t *testing.T) {
	observed, err := ofEvidences(t,
		findingsEvidence(t, evidence.SubtypeCodeQuality, "a", "b"),
		findingsEvidence(t, evidence.SubtypeSAST),
	).Standing()

	require.NoError(t, err)
	assert.Equal(t, map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"a", "b"}, evidence.SubtypeSAST: nil}, observed.Findings().BySubtype())
	assert.False(t, observed.Findings().Knows(evidence.SubtypeSecrets))
}

func TestStandingFilesAFingerprintUnderTheSubtypeOfTheFirstEvidenceThatReportedIt(t *testing.T) {
	observed, err := ofEvidences(t,
		findingsEvidence(t, evidence.SubtypeSAST, "shared"),
		findingsEvidence(t, evidence.SubtypeCodeQuality, "shared", "own"),
	).Standing()

	require.NoError(t, err)
	assert.Equal(t, map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"own"}, evidence.SubtypeSAST: {"shared"}}, observed.Findings().BySubtype())
}

func TestStandingMergesTheEvidenceOfTheSameSubtype(t *testing.T) {
	observed, err := ofEvidences(t,
		findingsEvidence(t, evidence.SubtypeCodeQuality, "a"),
		findingsEvidence(t, evidence.SubtypeSAST, "s"),
		findingsEvidence(t, evidence.SubtypeCodeQuality, "b"),
	).Standing()

	require.NoError(t, err)
	assert.Equal(t, map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"a", "b"}, evidence.SubtypeSAST: {"s"}}, observed.Findings().BySubtype())
}

func TestStandingKnowsTheViolationsOnlyWhenArchitectureWasEvaluated(t *testing.T) {
	without, err := ofEvidences(t, coverageEvidence(t, 10, 5)).Standing()
	require.NoError(t, err)
	clean, err := ofEvidences(t, violationsEvidence(t)).Standing()
	require.NoError(t, err)
	broken, err := ofEvidences(t, violationsEvidence(t, "r1", "r2")).Standing()
	require.NoError(t, err)

	assert.False(t, without.Violations().IsKnown())
	assert.True(t, clean.Violations().IsKnown())
	assert.Empty(t, clean.ViolationIDs())
	assert.Len(t, broken.ViolationIDs(), 2)
}

func TestStandingMeasuresTheCoverageOnlyWhenCoverageWasSubmitted(t *testing.T) {
	without, err := ofEvidences(t, findingsEvidence(t, evidence.SubtypeCodeQuality, "a")).Standing()
	require.NoError(t, err)
	measured, err := ofEvidences(t, coverageEvidence(t, 10, 5)).Standing()
	require.NoError(t, err)

	_, known := without.Coverage().Percent()
	percent, measuredKnown := measured.Coverage().Percent()

	assert.False(t, known)
	require.True(t, measuredKnown)
	assert.InDelta(t, 50, percent, 0.001)
}

func TestToolFailuresAreTheFailuresOfEveryExecutionEvidence(t *testing.T) {
	none := ofEvidences(t, coverageEvidence(t, 10, 5))
	some := ofEvidences(t, failureEvidence(t, "pmd"), failureEvidence(t, "semgrep"))

	assert.Empty(t, none.ToolFailures())
	require.Len(t, some.ToolFailures(), 2)
	assert.Equal(t, "pmd", some.ToolFailures()[0].Tool())
}

func TestOnlyWhatIsNewKeepsTheNewFindingsAndTheNewViolations(t *testing.T) {
	made := ofEvidences(t,
		findingsEvidence(t, evidence.SubtypeCodeQuality, "old", "new"),
		violationsEvidence(t, "kept", "fresh"),
		coverageEvidence(t, 10, 5),
	)
	current, err := made.Standing()
	require.NoError(t, err)
	reference := standing.New(casefiletest.KnownFindings([]string{"old"}), standing.KnownViolations([]string{"kept:src:dst"}), standing.Unmeasured())
	compared := comparison.Between(reference, current)

	narrowed, err := made.OnlyWhatIsNew(compared)

	require.NoError(t, err)
	quality, _ := narrowed.Content(evidence.SubtypeCodeQuality)
	require.Len(t, quality.(finding.Content).Findings(), 1)
	assert.Equal(t, "new", quality.(finding.Content).Findings()[0].ID().Value())
	architectural, _ := narrowed.Content(evidence.SubtypeArchitecture)
	assert.Len(t, architectural.(architecture.Content).Violations(), 1)
	_, coverageKept := narrowed.Content(evidence.SubtypeCoverage)
	assert.True(t, coverageKept)
	assert.Len(t, narrowed.Findings(), 2, "what the case file found does not shrink")
	original, _ := made.Content(evidence.SubtypeCodeQuality)
	assert.Len(t, original.(finding.Content).Findings(), 2, "the dossier it came from is not changed")
}

func TestStandingRemembersTheFormerNameOfTheViolationsBetweenLayers(t *testing.T) {
	between, err := architecture.NewViolation("r", "ui/a", "infra/x", "m", architecture.BetweenLayers("ui", "infra"))
	require.NoError(t, err)
	plain, err := architecture.NewViolation("r", "db/a", "infra/x", "m")
	require.NoError(t, err)
	content, err := architecture.NewContent([]architecture.Violation{between, plain})
	require.NoError(t, err)

	current, err := ofEvidences(t, content).Standing()
	require.NoError(t, err)
	renamed := standing.New(standing.UnknownFindings(), standing.KnownViolations([]string{"r:ui:infra", "r:db:infra"}), standing.Unmeasured()).RenamedAfter(current)

	assert.Equal(t, []string{"r:db:infra", "r:ui/a->infra/x"}, renamed.ViolationIDs())
}

func TestStandingIsOfAnIncompleteAnalysisOnlyWhenAToolFailed(t *testing.T) {
	complete, err := ofEvidences(t, findingsEvidence(t, evidence.SubtypeCodeQuality, "a")).Standing()
	require.NoError(t, err)
	incomplete, err := ofEvidences(t, findingsEvidence(t, evidence.SubtypeCodeQuality, "a"), failureEvidence(t, "pmd")).Standing()
	require.NoError(t, err)

	assert.True(t, complete.IsComplete())
	assert.False(t, incomplete.IsComplete())
}

func foundAs(t *testing.T, fingerprint string, severity finding.Severity) finding.Finding {
	t.Helper()
	id, err := finding.NewFingerprintID(fingerprint)
	require.NoError(t, err)
	made, err := finding.NewFinding("tool", "rule", severity, "f.go", 1, "msg", id)
	require.NoError(t, err)
	return made
}

func contentOf(t *testing.T, findings ...finding.Finding) evidence.Content {
	t.Helper()
	content, err := finding.NewContent(evidence.SubtypeCodeQuality, findings)
	require.NoError(t, err)
	return content
}

func TestOfListsTheWorstSeverityOfAFindingTwoEvidencesReportedWithAnother(t *testing.T) {
	for name, held := range map[string][]evidence.Content{
		"the worst comes last":  {contentOf(t, foundAs(t, "a", finding.SeverityNote)), contentOf(t, foundAs(t, "b", finding.SeverityWarning), foundAs(t, "a", finding.SeverityError))},
		"the worst comes first": {contentOf(t, foundAs(t, "a", finding.SeverityError)), contentOf(t, foundAs(t, "b", finding.SeverityWarning), foundAs(t, "a", finding.SeverityNote))},
	} {
		t.Run(name, func(t *testing.T) {
			made := ofEvidences(t, held...)

			listed := made.Findings()

			require.Len(t, listed, 2)
			assert.Equal(t, "a", listed[0].ID().Value())
			assert.Equal(t, finding.SeverityError, listed[0].Severity())
			assert.Equal(t, "b", listed[1].ID().Value())
			content, present := made.Content(evidence.SubtypeCodeQuality)
			require.True(t, present)
			assert.Equal(t, listed, content.(finding.Content).Findings())
		})
	}
}
