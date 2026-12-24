package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/casefiletest"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/license"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/toolexecution"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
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

func (unstorableContent) Type() evidence.Type       { return evidence.SubtypeCodeQuality.Type() }
func (unstorableContent) Subtype() evidence.Subtype { return evidence.SubtypeCodeQuality }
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
