package evidencedto_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/license"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/toolexecution"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/language"
)

func TestFindingsEvidenceRoundTrip(t *testing.T) {
	original := buildFindingsEvidence(t)

	dto := toDTO(t, original)
	assert.Equal(t, original.ID().String(), dto.ID)
	assert.Equal(t, original.Subtype().String(), dto.Subtype)
	require.Len(t, dto.Findings, 1)
	assert.Equal(t, "spotbugs", dto.Findings[0].Tool)

	back, err := evidencedto.EvidenceToDomain(dto)
	require.NoError(t, err)
	assert.True(t, original.ID().Equal(back.ID()))
	fc, ok := back.Content().(finding.Content)
	require.True(t, ok)
	assert.Len(t, fc.Findings(), 1)
}

func TestCoverageEvidenceRoundTrip(t *testing.T) {
	original := buildCoverageEvidence(t)

	dto := toDTO(t, original)
	require.NotNil(t, dto.Coverage)
	assert.Equal(t, 100, dto.Coverage.TotalLines)
	assert.Equal(t, 80, dto.Coverage.CoveredLines)
	require.Len(t, dto.Coverage.ByLanguage, 1)
	assert.Equal(t, "go", dto.Coverage.ByLanguage[0].Language)

	back, err := evidencedto.EvidenceToDomain(dto)
	require.NoError(t, err)
	cc, ok := back.Content().(coverage.Content)
	require.True(t, ok)
	assert.Equal(t, 100, cc.TotalLines())
}

func TestCoverageEvidenceKeepsTheFilesWithoutAnyTestOnTheRoundTrip(t *testing.T) {
	content, err := coverage.NewContent(10, 4, nil, coverage.Untested("b.go", "a.go"))
	require.NoError(t, err)
	original, err := casefileagg.NewEvidence(evidence.SubtypeCoverage, casefiletest.Source(t, "bazel"), content, time.Now().UTC())
	require.NoError(t, err)

	dto := toDTO(t, original)
	require.NotNil(t, dto.Coverage)
	assert.Equal(t, []string{"a.go", "b.go"}, dto.Coverage.UntestedFiles)

	back, err := evidencedto.EvidenceToDomain(dto)
	require.NoError(t, err)
	cc, ok := back.Content().(coverage.Content)
	require.True(t, ok)
	assert.Equal(t, []string{"a.go", "b.go"}, cc.UntestedFiles())
}

func TestLicenseEvidenceRoundTrip(t *testing.T) {
	original := buildLicenseEvidence(t)

	dto := toDTO(t, original)
	require.NotNil(t, dto.License)
	require.Len(t, dto.License.Dependencies, 1)
	assert.Equal(t, "lib", dto.License.Dependencies[0].Name)

	back, err := evidencedto.EvidenceToDomain(dto)
	require.NoError(t, err)
	lc, ok := back.Content().(license.Content)
	require.True(t, ok)
	assert.Len(t, lc.Dependencies(), 1)
}

func TestArchitectureEvidenceRoundTrip(t *testing.T) {
	original := buildArchitectureEvidence(t)

	dto := toDTO(t, original)
	require.NotNil(t, dto.Architecture)
	require.Len(t, dto.Architecture.Violations, 1)
	assert.Equal(t, "layer-dependency", dto.Architecture.Violations[0].Rule)
	assert.Equal(t, "domain/foo", dto.Architecture.Violations[0].SourcePkg)
	assert.Equal(t, "infra/bar", dto.Architecture.Violations[0].TargetPkg)

	back, err := evidencedto.EvidenceToDomain(dto)
	require.NoError(t, err)
	ac, ok := back.Content().(architecture.Content)
	require.True(t, ok)
	assert.Len(t, ac.Violations(), 1)
}

func TestToolExecutionEvidenceRoundTrip(t *testing.T) {
	original := buildToolExecutionEvidence(t)

	dto := toDTO(t, original)
	require.NotNil(t, dto.ToolExecution)
	require.Len(t, dto.ToolExecution.Failures, 2)
	assert.Equal(t, "pmd", dto.ToolExecution.Failures[0].Tool)
	assert.Equal(t, "exit code 1: analyzer crashed", dto.ToolExecution.Failures[0].Reason)

	back, err := evidencedto.EvidenceToDomain(dto)
	require.NoError(t, err)
	tec, ok := back.Content().(toolexecution.Content)
	require.True(t, ok)
	require.Len(t, tec.Failures(), 2)
	assert.Equal(t, "spotbugs", tec.Failures()[1].Tool())
	assert.Equal(t, "timed out after 300s", tec.Failures()[1].Reason())
}

func TestEvidenceToDomainToolExecutionMissingPayloadRejected(t *testing.T) {
	dto := evidencedto.Evidence{
		Subtype:     evidence.SubtypeToolExecution.String(),
		Source:      "sarif",
		CollectedAt: time.Now().UTC(),
	}
	_, err := evidencedto.EvidenceToDomain(dto)
	require.Error(t, err)
	assert.ErrorIs(t, err, evidencedto.ErrIncompatibleEvidence)
}

func TestEvidenceToDomainToolExecutionInvalidFailureRejected(t *testing.T) {
	dto := evidencedto.Evidence{
		Subtype:       evidence.SubtypeToolExecution.String(),
		Source:        "sarif",
		CollectedAt:   time.Now().UTC(),
		ToolExecution: &evidencedto.ToolExecution{Failures: []evidencedto.ToolFailure{{Tool: "", Reason: "x"}}},
	}
	_, err := evidencedto.EvidenceToDomain(dto)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failures[0]: invalid tool execution failure: tool must not be empty")
}

func TestEvidenceToDomainArchitectureMissingPayloadRejected(t *testing.T) {
	dto := evidencedto.Evidence{
		Subtype:     evidence.SubtypeArchitecture.String(),
		Source:      "archtest",
		CollectedAt: time.Now().UTC(),
	}
	_, err := evidencedto.EvidenceToDomain(dto)
	require.Error(t, err)
	assert.ErrorIs(t, err, evidencedto.ErrIncompatibleEvidence)
}

func TestEvidenceToDomainWithoutIDGeneratesFresh(t *testing.T) {
	dto := evidencedto.Evidence{
		Subtype:     evidence.SubtypeCoverage.String(),
		Source:      "go-test",
		CollectedAt: time.Now().UTC(),
		Coverage:    &evidencedto.Coverage{TotalLines: 10, CoveredLines: 5},
	}

	_, err := evidencedto.EvidenceToDomain(dto)
	require.NoError(t, err)
}

func TestEvidenceToDomainCoverageMissingPayloadRejected(t *testing.T) {
	dto := evidencedto.Evidence{
		Subtype:     evidence.SubtypeCoverage.String(),
		Source:      "go-test",
		CollectedAt: time.Now().UTC(),
	}
	_, err := evidencedto.EvidenceToDomain(dto)
	require.Error(t, err)
	assert.ErrorIs(t, err, evidencedto.ErrIncompatibleEvidence)
}

func TestEvidenceToDomainLicenseMissingPayloadRejected(t *testing.T) {
	dto := evidencedto.Evidence{
		Subtype:     evidence.SubtypeLicense.String(),
		Source:      "scanner",
		CollectedAt: time.Now().UTC(),
	}
	_, err := evidencedto.EvidenceToDomain(dto)
	require.Error(t, err)
	assert.ErrorIs(t, err, evidencedto.ErrIncompatibleEvidence)
}

func TestEvidenceToDomainInvalidSubtypeRejected(t *testing.T) {
	dto := evidencedto.Evidence{Subtype: "nonsense"}
	_, err := evidencedto.EvidenceToDomain(dto)
	require.Error(t, err)
}

func buildFindingsEvidence(t *testing.T) casefileagg.Evidence {
	t.Helper()
	fp, err := finding.NewFingerprintID("deadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeef")
	require.NoError(t, err)
	f, err := finding.NewFinding("spotbugs", "rule1", finding.SeverityError, "file.go", 10, "msg", fp)
	require.NoError(t, err)
	content, err := finding.NewContent(evidence.SubtypeCodeQuality, []finding.Finding{f})
	require.NoError(t, err)
	ev, err := casefileagg.NewEvidence(evidence.SubtypeCodeQuality, casefiletest.Source(t, "spotbugs"), content, time.Now().UTC())
	require.NoError(t, err)
	return ev
}

func buildCoverageEvidence(t *testing.T) casefileagg.Evidence {
	t.Helper()
	lang, err := language.NewLanguage("go")
	require.NoError(t, err)
	lc, err := coverage.NewLanguageStats(lang, 100, 80)
	require.NoError(t, err)
	content, err := coverage.NewContent(100, 80, []coverage.LanguageStats{lc})
	require.NoError(t, err)
	ev, err := casefileagg.NewEvidence(evidence.SubtypeCoverage, casefiletest.Source(t, "go-test"), content, time.Now().UTC())
	require.NoError(t, err)
	return ev
}

func buildArchitectureEvidence(t *testing.T) casefileagg.Evidence {
	t.Helper()
	av, err := architecture.NewViolation("layer-dependency", "domain/foo", "infra/bar", "domain imports infra")
	require.NoError(t, err)
	content, err := architecture.NewContent([]architecture.Violation{av})
	require.NoError(t, err)
	ev, err := casefileagg.NewEvidence(evidence.SubtypeArchitecture, casefiletest.Source(t, "archtest"), content, time.Now().UTC())
	require.NoError(t, err)
	return ev
}

func buildToolExecutionEvidence(t *testing.T) casefileagg.Evidence {
	t.Helper()
	f1, err := toolexecution.NewFailure("pmd", "exit code 1: analyzer crashed")
	require.NoError(t, err)
	f2, err := toolexecution.NewFailure("spotbugs", "timed out after 300s")
	require.NoError(t, err)
	content, err := toolexecution.NewContent([]toolexecution.Failure{f1, f2})
	require.NoError(t, err)
	ev, err := casefileagg.NewEvidence(evidence.SubtypeToolExecution, casefiletest.Source(t, "sarif"), content, time.Now().UTC())
	require.NoError(t, err)
	return ev
}

func buildLicenseEvidence(t *testing.T) casefileagg.Evidence {
	t.Helper()
	dl, err := license.NewDependency("lib", "1.0", "MIT")
	require.NoError(t, err)
	content, err := license.NewContent([]license.Dependency{dl})
	require.NoError(t, err)
	ev, err := casefileagg.NewEvidence(evidence.SubtypeLicense, casefiletest.Source(t, "scanner"), content, time.Now().UTC())
	require.NoError(t, err)
	return ev
}

func TestBridgeFindingProvenanceRoundTrip(t *testing.T) {
	fp, err := finding.NewFingerprintID("fp1")
	require.NoError(t, err)
	bridged, err := finding.NewFinding("shellcheck", "SC2086", finding.SeverityWarning, "a.sh", 3, "quote", fp)
	require.NoError(t, err)
	content, err := finding.NewContent(evidence.SubtypeCodeQuality, []finding.Finding{bridged.WithProvenance(evidence.ProvenanceBridge)})
	require.NoError(t, err)
	original, err := casefileagg.NewEvidence(evidence.SubtypeCodeQuality, casefiletest.Source(t, "shellcheck"), content, time.Now())
	require.NoError(t, err)

	dto := toDTO(t, original)
	require.Len(t, dto.Findings, 1)
	assert.Equal(t, "bridge", dto.Findings[0].Provenance)

	back, err := evidencedto.EvidenceToDomain(dto)
	require.NoError(t, err)
	got := back.Content().(finding.Content).Findings()[0]
	assert.Equal(t, evidence.ProvenanceBridge, got.Provenance())
}

func TestCatalogFindingDTOHasEmptyOrCatalogProvenance(t *testing.T) {
	dto := toDTO(t, buildFindingsEvidence(t))

	assert.Equal(t, "catalog", dto.Findings[0].Provenance)
}

func TestBridgeToolFailureProvenanceRoundTrip(t *testing.T) {
	dto := evidencedto.Evidence{
		Subtype:     evidence.SubtypeToolExecution.String(),
		Source:      "shellcheck",
		CollectedAt: time.Now(),
		ToolExecution: &evidencedto.ToolExecution{Failures: []evidencedto.ToolFailure{
			{Tool: "shellcheck", Reason: "no SARIF produced", Provenance: "bridge"},
		}},
	}

	domainEvidence, err := evidencedto.EvidenceToDomain(dto)
	require.NoError(t, err)
	failures := domainEvidence.Content().(toolexecution.Content).Failures()
	require.Len(t, failures, 1)
	assert.Equal(t, evidence.ProvenanceBridge, failures[0].Provenance())

	back := toDTO(t, domainEvidence)
	assert.Equal(t, "bridge", back.ToolExecution.Failures[0].Provenance)
}

func TestEvidenceToDomainRejectsUnknownProvenance(t *testing.T) {
	dto := evidencedto.Evidence{
		Subtype:     evidence.SubtypeToolExecution.String(),
		Source:      "x",
		CollectedAt: time.Now(),
		ToolExecution: &evidencedto.ToolExecution{Failures: []evidencedto.ToolFailure{
			{Tool: "x", Reason: "r", Provenance: "magic"},
		}},
	}

	_, err := evidencedto.EvidenceToDomain(dto)

	require.Error(t, err)
}

func TestEvidenceToDomainFindingSubtypeWithoutFindingsRejected(t *testing.T) {
	dto := evidencedto.Evidence{
		Subtype:     evidence.SubtypeCodeQuality.String(),
		Source:      "sarif",
		CollectedAt: time.Now().UTC(),
		Coverage:    &evidencedto.Coverage{TotalLines: 10, CoveredLines: 5},
	}

	_, err := evidencedto.EvidenceToDomain(dto)

	require.Error(t, err)
	assert.ErrorIs(t, err, evidencedto.ErrIncompatibleEvidence)
}

func TestEvidenceToDomainFindingSubtypeWithAnEmptyListOfFindingsIsValid(t *testing.T) {
	dto := evidencedto.Evidence{
		Subtype:     evidence.SubtypeCodeQuality.String(),
		Source:      "sarif",
		CollectedAt: time.Now().UTC(),
		Findings:    []evidencedto.Finding{},
	}

	converted, err := evidencedto.EvidenceToDomain(dto)

	require.NoError(t, err)
	content, isFindings := converted.Content().(finding.Content)
	require.True(t, isFindings)
	assert.Empty(t, content.Findings())
}

func TestFromContentGivesTheEvidenceAnIDOfItsOwn(t *testing.T) {
	held := buildFindingsEvidence(t)

	first, err := evidencedto.FromContent(held.Subtype(), held.Source().String(), held.Content(), held.CollectedAt())
	require.NoError(t, err)
	second, err := evidencedto.FromContent(held.Subtype(), held.Source().String(), held.Content(), held.CollectedAt())
	require.NoError(t, err)

	_, parseErr := casefileagg.ParseEvidenceID(first.ID)
	require.NoError(t, parseErr)
	assert.NotEqual(t, first.ID, second.ID)
}

func TestArchitectureEvidenceKeepsTheLayersOfAViolation(t *testing.T) {
	between, err := architecture.NewViolation("layer-dependency", "domain/foo", "infra/bar", "domain imports infra", architecture.BetweenLayers("domain", "infra"))
	require.NoError(t, err)
	content, err := architecture.NewContent([]architecture.Violation{between})
	require.NoError(t, err)
	original, err := casefileagg.NewEvidence(evidence.SubtypeArchitecture, casefiletest.Source(t, "archtest"), content, time.Now().UTC())
	require.NoError(t, err)

	dto := toDTO(t, original)
	back, err := evidencedto.EvidenceToDomain(dto)
	require.NoError(t, err)

	violation := dto.Architecture.Violations[0]
	assert.Equal(t, "domain", violation.SourceLayer)
	assert.Equal(t, "infra", violation.TargetLayer)
	assert.Equal(t, between.ID(), violation.ID())
	assert.Equal(t, "layer-dependency:domain/foo->infra/bar", violation.ID())
	restored := back.Content().(architecture.Content).Violations()[0]
	assert.Equal(t, between.Layers(), restored.Layers())
}

func TestEvidenceToDomainRefusesAViolationWithOnlyOneLayer(t *testing.T) {
	dto := evidencedto.Evidence{
		Subtype:      "architecture",
		Source:       "archtest",
		CollectedAt:  time.Now().UTC(),
		Architecture: &evidencedto.Architecture{Violations: []evidencedto.Violation{{Rule: "r", SourcePkg: "a", TargetPkg: "b", SourceLayer: "domain", Message: "m"}}},
	}

	_, err := evidencedto.EvidenceToDomain(dto)

	assert.ErrorIs(t, err, architecture.ErrInvalidViolation)
}

func TestViolationWithoutLayersKeepsTheOldIdentity(t *testing.T) {
	assert.Equal(t, "r:a:b", evidencedto.Violation{Rule: "r", SourcePkg: "a", TargetPkg: "b"}.ID())
}

func TestEvidenceToDomainRefusesAnEvidenceWithMoreThanOneContent(t *testing.T) {
	collected := time.Now().UTC()
	tests := []struct {
		name  string
		input evidencedto.Evidence
	}{
		{"findings and coverage", evidencedto.Evidence{Subtype: "coverage", Source: "bazel", CollectedAt: collected,
			Findings: []evidencedto.Finding{}, Coverage: &evidencedto.Coverage{TotalLines: 1, CoveredLines: 1}}},
		{"architecture beside license", evidencedto.Evidence{Subtype: "architecture", Source: "a", CollectedAt: collected,
			Architecture: &evidencedto.Architecture{}, License: &evidencedto.License{}}},
		{"findings beside tool execution", evidencedto.Evidence{Subtype: "code_quality", Source: "a", CollectedAt: collected,
			Findings: []evidencedto.Finding{}, ToolExecution: &evidencedto.ToolExecution{}}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := evidencedto.EvidenceToDomain(testCase.input)

			require.ErrorIs(t, err, evidencedto.ErrIncompatibleEvidence)
			assert.Contains(t, err.Error(), "exactly one")
		})
	}
}
