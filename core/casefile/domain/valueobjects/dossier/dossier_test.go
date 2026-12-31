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
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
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
	submissions := make([]dossier.Submission, 0, len(held))
	for _, content := range held {
		submissions = append(submissions, dossier.Submitted(casefiletest.Source(t, "tool"), content))
	}
	made, err := dossier.Of(submissions)
	require.NoError(t, err)
	return made
}

func ofSubmissions(t *testing.T, submissions ...dossier.Submission) dossier.Dossier {
	t.Helper()
	made, err := dossier.Of(submissions)
	require.NoError(t, err)
	return made
}

func foundIn(t *testing.T, fingerprint, file string) finding.Finding {
	t.Helper()
	id, err := finding.NewFingerprintID(fingerprint)
	require.NoError(t, err)
	made, err := finding.NewFinding("tool", "rule", finding.SeverityWarning, file, 1, "msg", id)
	require.NoError(t, err)
	return made
}

func qualityOf(t *testing.T, findings ...finding.Finding) evidence.Content {
	t.Helper()
	content, err := finding.NewContent(evidence.SubtypeCodeQuality, findings)
	require.NoError(t, err)
	return content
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

func TestStandingFilesAFingerprintUnderTheSmallestSubtypeThatReportedItWhateverTheOrder(t *testing.T) {
	sast := findingsEvidence(t, evidence.SubtypeSAST, "shared")
	quality := findingsEvidence(t, evidence.SubtypeCodeQuality, "shared", "own")
	for name, held := range map[string][]evidence.Content{"sast first": {sast, quality}, "quality first": {quality, sast}} {
		t.Run(name, func(t *testing.T) {
			observed, err := ofEvidences(t, held...).Standing()

			require.NoError(t, err)
			assert.Equal(t, map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"own", "shared"}, evidence.SubtypeSAST: nil}, observed.Findings().BySubtype())
		})
	}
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

func TestTheObservationFilesEachFindingWithTheSourceThatReportedItAndItsFile(t *testing.T) {
	made := ofSubmissions(t,
		dossier.Submitted(casefiletest.Source(t, "clippy"), qualityOf(t, foundIn(t, "a", "src/lib.rs"))),
		dossier.Submitted(casefiletest.Source(t, "eslint"), qualityOf(t, foundIn(t, "b", "web/app.ts"))),
	)

	observed, err := made.Standing()

	require.NoError(t, err)
	clippy, eslint := casefiletest.Source(t, "clippy"), casefiletest.Source(t, "eslint")
	assert.Equal(t, map[string]standing.Origin{
		"a": standing.NewOrigin(clippy, "src/lib.rs"),
		"b": standing.NewOrigin(eslint, "web/app.ts"),
	}, observed.Findings().Origins())
}

func TestAFindingTwoSourcesReportedIsFiledWithTheSmallestSourceWhateverTheOrder(t *testing.T) {
	clippy := dossier.Submitted(casefiletest.Source(t, "clippy"), qualityOf(t, foundIn(t, "a", "x.rs")))
	eslint := dossier.Submitted(casefiletest.Source(t, "eslint"), qualityOf(t, foundIn(t, "a", "x.rs")))
	for name, submissions := range map[string][]dossier.Submission{"clippy first": {clippy, eslint}, "eslint first": {eslint, clippy}} {
		t.Run(name, func(t *testing.T) {
			observed, err := ofSubmissions(t, submissions...).Standing()

			require.NoError(t, err)
			assert.Equal(t, map[string]standing.Origin{"a": standing.NewOrigin(casefiletest.Source(t, "clippy"), "x.rs")}, observed.Findings().Origins())
		})
	}
}

func TestAFindingOneSourceReportedInTwoFilesIsFiledWithTheSmallestFileWhateverTheOrder(t *testing.T) {
	source := casefiletest.Source(t, "eslint")
	first := dossier.Submitted(source, qualityOf(t, foundIn(t, "a", "web/a.ts")))
	second := dossier.Submitted(source, qualityOf(t, foundIn(t, "a", "web/b.ts")))
	for name, submissions := range map[string][]dossier.Submission{"a first": {first, second}, "b first": {second, first}} {
		t.Run(name, func(t *testing.T) {
			observed, err := ofSubmissions(t, submissions...).Standing()

			require.NoError(t, err)
			assert.Equal(t, map[string]standing.Origin{"a": standing.NewOrigin(source, "web/a.ts")}, observed.Findings().Origins())
		})
	}
}

func TestAViolationTwoSourcesReportedIsFiledWithTheSmallestSourceWhateverTheOrder(t *testing.T) {
	violation, err := architecture.NewViolation("deps", "internal/domain/payment", "internal/infra", "message")
	require.NoError(t, err)
	content, err := architecture.NewContent([]architecture.Violation{violation})
	require.NoError(t, err)
	archtest := dossier.Submitted(casefiletest.Source(t, "archtest"), content)
	dddcheck := dossier.Submitted(casefiletest.Source(t, "dddcheck"), content)
	for name, submissions := range map[string][]dossier.Submission{"archtest first": {archtest, dddcheck}, "dddcheck first": {dddcheck, archtest}} {
		t.Run(name, func(t *testing.T) {
			observed, err := ofSubmissions(t, submissions...).Standing()

			require.NoError(t, err)
			assert.Equal(t, map[string]standing.Origin{violation.ID(): standing.NewOrigin(casefiletest.Source(t, "archtest"), "internal/domain/payment")}, observed.Violations().Origins())
		})
	}
}

func TestTheFindingListedForAFingerprintDoesNotDependOnTheOrderOfEvidencesOfTheSameSeverity(t *testing.T) {
	withMessage := func(message string) evidence.Content {
		id, err := finding.NewFingerprintID("a")
		require.NoError(t, err)
		made, err := finding.NewFinding("tool", "rule", finding.SeverityWarning, "f.go", 1, message, id)
		require.NoError(t, err)
		return contentOf(t, made)
	}
	for name, held := range map[string][]evidence.Content{"alpha first": {withMessage("alpha"), withMessage("beta")}, "beta first": {withMessage("beta"), withMessage("alpha")}} {
		t.Run(name, func(t *testing.T) {
			listed := ofEvidences(t, held...).Findings()

			require.Len(t, listed, 1)
			assert.Equal(t, "alpha", listed[0].Message())
		})
	}
}

func TestTheObservationSaysWhichSourcesSubmittedEachKindEvenWithoutFindings(t *testing.T) {
	made := ofSubmissions(t,
		dossier.Submitted(casefiletest.Source(t, "clippy"), qualityOf(t, foundIn(t, "a", "src/lib.rs"))),
		dossier.Submitted(casefiletest.Source(t, "eslint"), qualityOf(t)),
	)
	observed, err := made.Standing()
	require.NoError(t, err)
	previous := standing.New(
		casefiletest.KnownFindings([]string{"typed", "rust", "other"}).WithOrigins(map[string]standing.Origin{
			"typed": standing.NewOrigin(casefiletest.Source(t, "eslint"), "web/app.ts"),
			"rust":  standing.NewOrigin(casefiletest.Source(t, "clippy"), "src/gone.rs"),
			"other": standing.NewOrigin(casefiletest.Source(t, "semgrep"), "src/other.rs"),
		}), standing.UnknownViolations(), standing.Unmeasured())

	ratcheted := previous.RatchetedBy(observed)

	assert.Equal(t, []string{"other"}, ratcheted.Fingerprints())
}

func TestTheObservationFilesEachViolationWithItsSourceAndTheDirectoryOfItsPackage(t *testing.T) {
	pathed, err := architecture.NewViolation("deps", "internal/domain/payment", "internal/infra", "message")
	require.NoError(t, err)
	dotted, err := architecture.NewViolation("deps", "com.api", "com.db", "message")
	require.NoError(t, err)
	content, err := architecture.NewContent([]architecture.Violation{pathed, dotted})
	require.NoError(t, err)

	observed, err := ofSubmissions(t, dossier.Submitted(casefiletest.Source(t, "archtest"), content)).Standing()

	require.NoError(t, err)
	archtest := casefiletest.Source(t, "archtest")
	assert.Equal(t, map[string]standing.Origin{
		pathed.ID(): standing.NewOrigin(archtest, "internal/domain/payment"),
		dotted.ID(): standing.NewOrigin(archtest, ""),
	}, observed.Violations().Origins())
}

func TestTheObservationSaysTheScopeItLookedAt(t *testing.T) {
	pattern, err := projectvo.NewTargetPattern("//backend/...")
	require.NoError(t, err)
	scope, err := projectvo.NewScope(pattern, nil)
	require.NoError(t, err)

	observed, err := ofEvidences(t, findingsEvidence(t, evidence.SubtypeCodeQuality, "a")).LookingAt(scope).Standing()

	require.NoError(t, err)
	looked, scoped := observed.Scope()
	assert.True(t, scoped)
	assert.Equal(t, "//backend/...", looked.Pattern().String())
	unscoped, err := ofEvidences(t, findingsEvidence(t, evidence.SubtypeCodeQuality, "a")).Standing()
	require.NoError(t, err)
	_, scoped = unscoped.Scope()
	assert.False(t, scoped)
}

func scopeOver(t *testing.T, pattern string) projectvo.Scope {
	t.Helper()
	parsed, err := projectvo.NewTargetPattern(pattern)
	require.NoError(t, err)
	scope, err := projectvo.NewScope(parsed, nil)
	require.NoError(t, err)
	return scope
}

func TestAFindingOutsideTheScopeOfTheRunThatSawItHasNoKnownPlaceButKeepsItsSource(t *testing.T) {
	content := qualityOf(t, foundIn(t, "inside", "apps/server/a.go"), foundIn(t, "outside", "apps/web/x.go"))

	observed, err := ofEvidences(t, content).LookingAt(scopeOver(t, "//apps/server/...")).Standing()

	require.NoError(t, err)
	tool := casefiletest.Source(t, "tool")
	assert.Equal(t, map[string]standing.Origin{
		"inside":  standing.NewOrigin(tool, "apps/server/a.go"),
		"outside": standing.NewOrigin(tool, ""),
	}, observed.Findings().Origins())
}

func TestAFindingKeepsItsPlaceWhenTheRunSaysNoScope(t *testing.T) {
	observed, err := ofEvidences(t, qualityOf(t, foundIn(t, "a", "apps/web/x.go"))).Standing()

	require.NoError(t, err)
	assert.Equal(t, map[string]standing.Origin{"a": standing.NewOrigin(casefiletest.Source(t, "tool"), "apps/web/x.go")}, observed.Findings().Origins())
}

func TestAViolationOutsideTheScopeOfTheRunThatSawItHasNoKnownDirectoryButKeepsItsSource(t *testing.T) {
	inside, err := architecture.NewViolation("r", "apps/server/core", "apps/server/infra", "m")
	require.NoError(t, err)
	outside, err := architecture.NewViolation("r", "apps/web/ui", "apps/web/infra", "m")
	require.NoError(t, err)
	content, err := architecture.NewContent([]architecture.Violation{inside, outside})
	require.NoError(t, err)

	observed, err := ofEvidences(t, content).LookingAt(scopeOver(t, "//apps/server/...")).Standing()

	require.NoError(t, err)
	tool := casefiletest.Source(t, "tool")
	assert.Equal(t, map[string]standing.Origin{
		inside.ID():  standing.NewOrigin(tool, "apps/server/core"),
		outside.ID(): standing.NewOrigin(tool, ""),
	}, observed.Violations().Origins())
}

func TestAFindingTwoSourcesReportedUnderTwoSubtypesIsFiledWithOneSubmissionWhateverTheOrder(t *testing.T) {
	sast, err := finding.NewContent(evidence.SubtypeSAST, []finding.Finding{foundIn(t, "a", "x.go")})
	require.NoError(t, err)
	alpha := dossier.Submitted(casefiletest.Source(t, "alpha"), sast)
	beta := dossier.Submitted(casefiletest.Source(t, "beta"), qualityOf(t, foundIn(t, "a", "x.go")))
	nothingFromAlpha, err := finding.NewContent(evidence.SubtypeSAST, nil)
	require.NoError(t, err)
	later := ofSubmissions(t,
		dossier.Submitted(casefiletest.Source(t, "alpha"), nothingFromAlpha),
		dossier.Submitted(casefiletest.Source(t, "beta"), qualityOf(t)),
	)
	laterStanding, err := later.Standing()
	require.NoError(t, err)
	for name, submissions := range map[string][]dossier.Submission{"alpha first": {alpha, beta}, "beta first": {beta, alpha}} {
		t.Run(name, func(t *testing.T) {
			observed, err := ofSubmissions(t, submissions...).Standing()

			require.NoError(t, err)
			assert.Equal(t, map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"a"}, evidence.SubtypeSAST: nil}, observed.Findings().BySubtype())
			assert.Equal(t, map[string]standing.Origin{"a": standing.NewOrigin(casefiletest.Source(t, "beta"), "x.go")}, observed.Findings().Origins())
			assert.Empty(t, observed.RatchetedBy(laterStanding).Fingerprints(), "neither source reports it any more: it is resolved")
		})
	}
}

func TestTheCoverageObservedSaysTheScopeItWasMeasuredOver(t *testing.T) {
	observed, err := ofEvidences(t, coverageEvidence(t, 10, 5)).LookingAt(scopeOver(t, "//backend/...")).Standing()

	require.NoError(t, err)
	measuredOver, known := observed.Coverage().Scope()
	require.True(t, known)
	assert.Equal(t, "//backend/...", measuredOver.Pattern().String())
	unscoped, err := ofEvidences(t, coverageEvidence(t, 10, 5)).Standing()
	require.NoError(t, err)
	_, known = unscoped.Coverage().Scope()
	assert.False(t, known)
}

func TestTheObservationSaysWhatTheRunDidNotLookAt(t *testing.T) {
	tool := casefiletest.Source(t, "tool")
	left := standing.NewOrigin(tool, "apps/web/x.go")
	reference := standing.New(casefiletest.KnownFindings([]string{"left", "fixed"}).WithOrigins(map[string]standing.Origin{
		"left":  left,
		"fixed": standing.NewOrigin(tool, "apps/web/y.go"),
	}), standing.UnknownViolations(), standing.Unmeasured())

	observed, err := ofEvidences(t, qualityOf(t)).NotLookingAt([]standing.Origin{left}).Standing()
	unaware, unawareErr := ofEvidences(t, qualityOf(t)).Standing()

	require.NoError(t, err)
	require.NoError(t, unawareErr)
	assert.Equal(t, []string{"left"}, reference.RatchetedBy(observed).Fingerprints())
	assert.Empty(t, reference.RatchetedBy(unaware).Fingerprints())
}
