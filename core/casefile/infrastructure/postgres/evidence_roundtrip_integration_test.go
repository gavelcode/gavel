package postgres_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/casefiletest"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/license"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/toolexecution"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/language"
)

func bridgeFindingsEvidence(t *testing.T) casefileagg.Evidence {
	t.Helper()
	fp, err := finding.NewFingerprintID("fp-bridge")
	require.NoError(t, err)
	bridged, err := finding.NewFinding("shellcheck", "SC2086", finding.SeverityWarning, "run.sh", 3, "quote it", fp)
	require.NoError(t, err)
	fpCatalog, err := finding.NewFingerprintID("fp-catalog")
	require.NoError(t, err)
	catalog, err := finding.NewFinding("pmd", "Unused", finding.SeverityError, "Foo.java", 9, "unused", fpCatalog)
	require.NoError(t, err)
	content, err := finding.NewContent(evidence.SubtypeCodeQuality, []finding.Finding{bridged.WithProvenance(evidence.ProvenanceBridge), catalog})
	require.NoError(t, err)
	ev, err := casefileagg.NewEvidence(evidence.SubtypeCodeQuality, casefiletest.Source(t, "bridge"), content, time.Now().UTC())
	require.NoError(t, err)
	return ev
}

func licenseEvidence(t *testing.T) casefileagg.Evidence {
	t.Helper()
	first, err := license.NewDependency("github.com/stretchr/testify", "v1.9.0", "MIT")
	require.NoError(t, err)
	second, err := license.NewDependency("github.com/jackc/pgx", "v5.7.0", "BSD-3-Clause")
	require.NoError(t, err)
	content, err := license.NewContent([]license.Dependency{first, second})
	require.NoError(t, err)
	ev, err := casefileagg.NewEvidence(evidence.SubtypeLicense, casefiletest.Source(t, "go-licenses"), content, time.Now().UTC())
	require.NoError(t, err)
	return ev
}

func degradedBridgeToolExecutionEvidence(t *testing.T) casefileagg.Evidence {
	t.Helper()
	hard, err := toolexecution.NewFailure("pmd", "analyzer crashed")
	require.NoError(t, err)
	degraded, err := toolexecution.NewDegradedFailure("shellcheck", "no SARIF produced")
	require.NoError(t, err)
	content, err := toolexecution.NewContent([]toolexecution.Failure{hard, degraded.WithProvenance(evidence.ProvenanceBridge)})
	require.NoError(t, err)
	ev, err := casefileagg.NewEvidence(evidence.SubtypeToolExecution, casefiletest.Source(t, "bazel"), content, time.Now().UTC())
	require.NoError(t, err)
	return ev
}

func TestCaseFileRepoRoundTripOfEveryEvidenceContentType(t *testing.T) {
	conn := setupDB(t)
	project := insertTestProject(t, conn)
	repo := casefilepostgres.NewRepository(conn)
	ctx := context.Background()
	saved := []casefileagg.Evidence{
		bridgeFindingsEvidence(t),
		newCoverageEvidence(t),
		newNewCodeCoverageEvidence(t),
		licenseEvidence(t),
		newArchitectureEvidence(t),
		degradedBridgeToolExecutionEvidence(t),
	}
	caseFile := newTestCaseFile(t, project.ID(), "round-trip", "main")
	for _, ev := range saved {
		require.NoError(t, caseFile.AddEvidence(ev, time.Now().UTC()))
	}
	require.NoError(t, repo.Save(ctx, caseFile))

	found, err := repo.FindByID(ctx, testTenantID, caseFile.ID())

	require.NoError(t, err)
	loaded := found.Evidences()
	require.Len(t, loaded, len(saved))
	bySubtype := make(map[evidence.Subtype]casefileagg.Evidence, len(loaded))
	for _, ev := range loaded {
		bySubtype[ev.Subtype()] = ev
	}
	for _, want := range saved {
		got, ok := bySubtype[want.Subtype()]
		require.True(t, ok, "missing %s", want.Subtype())
		assert.Equal(t, want.ID(), got.ID(), want.Subtype().String())
		assert.Equal(t, want.Source(), got.Source(), want.Subtype().String())
		assert.Equal(t, want.Content(), got.Content(), want.Subtype().String())
	}
}

type unstorableContent struct{}

func (unstorableContent) Type() evidence.Type         { return evidence.SubtypeCodeQuality.Type() }
func (unstorableContent) Subtype() evidence.Subtype   { return evidence.SubtypeCodeQuality }
func (unstorableContent) Equal(evidence.Content) bool { return false }
func (unstorableContent) Merge(evidence.Content) (evidence.Content, error) {
	return unstorableContent{}, nil
}

func TestCaseFileRepoSaveFailsOnAContentTypeItCannotStore(t *testing.T) {
	conn := setupDB(t)
	project := insertTestProject(t, conn)
	repo := casefilepostgres.NewRepository(conn)
	ctx := context.Background()
	caseFile := newTestCaseFile(t, project.ID(), "unstorable", "main")
	ev, err := casefileagg.NewEvidence(evidence.SubtypeCodeQuality, casefiletest.Source(t, "mystery"), unstorableContent{}, time.Now().UTC())
	require.NoError(t, err)
	require.NoError(t, caseFile.AddEvidence(ev, time.Now().UTC()))

	err = repo.Save(ctx, caseFile)

	require.Error(t, err)
	var stored int
	require.NoError(t, conn.QueryRowContext(ctx, "SELECT count(*) FROM casefiles WHERE id = ?", caseFile.ID().UUID()).Scan(&stored))
	assert.Equal(t, 0, stored, "nothing is stored when a part cannot be")
}

func TestCaseFileRepoLoadFailsOnASubtypeItCannotRead(t *testing.T) {
	conn := setupDB(t)
	project := insertTestProject(t, conn)
	repo := casefilepostgres.NewRepository(conn)
	ctx := context.Background()
	caseFile := savedCaseFile(t, repo, project, "unreadable")
	_, err := conn.ExecContext(ctx,
		"INSERT INTO evidences (id, casefile_id, subtype, source, collected_at) VALUES (gen_random_uuid(), ?, 'tests', 'x', '2026-01-01T00:00:00Z')",
		caseFile.ID().UUID())
	require.NoError(t, err)

	_, err = repo.FindByID(ctx, testTenantID, caseFile.ID())

	assert.Error(t, err)
}

func richEvidenceOfEveryKind(t *testing.T) []casefileagg.Evidence {
	t.Helper()
	now := time.Now().UTC()
	findings := make([]finding.Finding, 0, 3)
	for index, severity := range []finding.Severity{finding.SeverityError, finding.SeverityWarning, finding.SeverityNote} {
		fp, err := finding.NewFingerprintID(fmt.Sprintf("fp-%d", index))
		require.NoError(t, err)
		made, err := finding.NewFinding("pmd", fmt.Sprintf("Rule%d", index), severity, fmt.Sprintf("src/File%d.java", index), index+1, fmt.Sprintf("message %d", index), fp)
		require.NoError(t, err)
		if index == 1 {
			made = made.WithProvenance(evidence.ProvenanceBridge)
		}
		findings = append(findings, made)
	}
	findingsContent, err := finding.NewContent(evidence.SubtypeCodeQuality, findings)
	require.NoError(t, err)

	goLang, err := language.NewLanguage("go")
	require.NoError(t, err)
	javaLang, err := language.NewLanguage("java")
	require.NoError(t, err)
	goStats, err := coverage.NewLanguageStats(goLang, 120, 90)
	require.NoError(t, err)
	javaStats, err := coverage.NewLanguageStats(javaLang, 80, 20)
	require.NoError(t, err)
	coverageContent, err := coverage.NewContent(200, 110, []coverage.LanguageStats{goStats, javaStats}, coverage.Untested("pkg/untested.go", "pkg/another.go"))
	require.NoError(t, err)

	patchContent, err := coverage.NewPatchContent(7, 9, coverage.NotMeasured("new/file.go", "new/other.go"))
	require.NoError(t, err)

	dependencies := make([]license.Dependency, 0, 3)
	for _, parts := range [][3]string{{"github.com/a/a", "v1.0.0", "MIT"}, {"github.com/b/b", "v2.1.0", "Apache-2.0"}, {"github.com/c/c", "v0.3.0", "GPL-3.0"}} {
		made, err := license.NewDependency(parts[0], parts[1], parts[2])
		require.NoError(t, err)
		dependencies = append(dependencies, made)
	}
	licenseContent, err := license.NewContent(dependencies)
	require.NoError(t, err)

	withLayers, err := architecture.NewViolation("layering", "ui/a", "infra/x", "a.go imports infra/x", architecture.BetweenLayers("ui", "infra"))
	require.NoError(t, err)
	sameInAnotherFile, err := architecture.NewViolation("layering", "ui/a", "infra/x", "b.go imports infra/x", architecture.BetweenLayers("ui", "infra"))
	require.NoError(t, err)
	withoutLayers, err := architecture.NewViolation("cycles", "pkg/a", "pkg/b", "cycle between a and b")
	require.NoError(t, err)
	architectureContent, err := architecture.NewContent([]architecture.Violation{withLayers, sameInAnotherFile, withoutLayers})
	require.NoError(t, err)

	hard, err := toolexecution.NewFailure("pmd", "analyzer crashed")
	require.NoError(t, err)
	soft, err := toolexecution.NewDegradedFailure("shellcheck", "no SARIF produced")
	require.NoError(t, err)
	executionContent, err := toolexecution.NewContent([]toolexecution.Failure{hard, soft.WithProvenance(evidence.ProvenanceBridge), hard.WithProvenance(evidence.ProvenanceBridge)})
	require.NoError(t, err)

	contents := []struct {
		subtype evidence.Subtype
		source  string
		content evidence.Content
	}{
		{evidence.SubtypeCodeQuality, "pmd", findingsContent},
		{evidence.SubtypeCoverage, "lcov", coverageContent},
		{evidence.SubtypeNewCodeCoverage, "diff-cover", patchContent},
		{evidence.SubtypeLicense, "go-licenses", licenseContent},
		{evidence.SubtypeArchitecture, "archtest", architectureContent},
		{evidence.SubtypeToolExecution, "bazel", executionContent},
	}
	made := make([]casefileagg.Evidence, 0, len(contents))
	for _, each := range contents {
		ev, err := casefileagg.NewEvidence(each.subtype, casefiletest.Source(t, each.source), each.content, now)
		require.NoError(t, err)
		made = append(made, ev)
	}
	return made
}

func TestWhatIsStoredOfEveryEvidenceKindSaysTheSameAsWhatWasSent(t *testing.T) {
	conn := setupDB(t)
	project := insertTestProject(t, conn)
	repo := casefilepostgres.NewRepository(conn)
	ctx := context.Background()
	sent := richEvidenceOfEveryKind(t)
	caseFile := newTestCaseFile(t, project.ID(), "resend", "main")
	for _, ev := range sent {
		require.NoError(t, caseFile.AddEvidence(ev, time.Now().UTC()))
	}
	require.NoError(t, repo.Save(ctx, caseFile))

	stored, err := repo.FindByID(ctx, testTenantID, caseFile.ID())
	require.NoError(t, err)

	require.Len(t, stored.Evidences(), len(sent))
	for _, ev := range sent {
		later := ev
		require.NoError(t, stored.AddEvidence(later, time.Now().UTC()), "sending %s again", ev.Subtype())
	}
	assert.Len(t, stored.Evidences(), len(sent))
}
