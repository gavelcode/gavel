package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	"github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	dbpkg "github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
)

func coverageOfFiles(id string, files ...evidencedto.FileCoverage) evidencedto.Evidence {
	return evidencedto.Evidence{
		ID:          id,
		Subtype:     "coverage",
		Source:      "lcov",
		CollectedAt: analysisEpoch,
		Coverage:    &evidencedto.Coverage{TotalLines: 100, CoveredLines: 80, ByFile: files},
	}
}

func TestAnEvidenceWhoseFilesCannotBeSavedIsNotStoredEither(t *testing.T) {
	database := setupDB(t)
	run := savedRun(t, database, "atomic")
	_, err := database.ExecContext(context.Background(),
		`INSERT INTO casefile_file_coverage (casefile_id, file_path, covered_lines, uncovered_lines) VALUES (?, 'a.go', '{0}', '{}')`, run.ID().String())
	require.NoError(t, err)
	repo := postgres.NewRepository(database)
	handler := ingestevidence.NewHandler(repo, postgres.NewFileCoverageStore(database))
	sent := coverageOfFiles(uuid.NewString(), evidencedto.FileCoverage{FilePath: "a.go", Covered: []int{1}})
	command, err := ingestevidence.NewCommand(testTenantID.String(), run.ID().String(), []evidencedto.Evidence{sent})
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), command)

	require.Error(t, err)
	assert.Equal(t, failure.Internal, failure.Of(err))
	stored, err := repo.FindByID(context.Background(), testTenantID, run.ID())
	require.NoError(t, err)
	assert.Empty(t, stored.Evidences(), "the evidence is stored with its files or not at all")
}

func TestAnEvidenceIsStoredWithItsFilesInOneRequest(t *testing.T) {
	database := setupDB(t)
	run := savedRun(t, database, "together")
	repo := postgres.NewRepository(database)
	handler := ingestevidence.NewHandler(repo, postgres.NewFileCoverageStore(database))
	sent := coverageOfFiles(uuid.NewString(), evidencedto.FileCoverage{FilePath: "a.go", Covered: []int{1, 2}, Uncovered: []int{3}})
	command, err := ingestevidence.NewCommand(testTenantID.String(), run.ID().String(), []evidencedto.Evidence{sent})
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), command)
	require.NoError(t, err)
	_, err = handler.Execute(context.Background(), command)
	require.NoError(t, err)

	stored, err := repo.FindByID(context.Background(), testTenantID, run.ID())
	require.NoError(t, err)
	assert.Len(t, stored.Evidences(), 1)
	got, err := storedCoverageOf(t, database, run.ID(), "a.go")
	require.NoError(t, err)
	assert.Equal(t, []int{1, 2}, got.Covered)
	assert.Equal(t, []int{3}, got.Uncovered)
}

func TestAnIngestWithFilesNeedsOnlyOneConnectionAtATime(t *testing.T) {
	database := setupDB(t)
	run := savedRun(t, database, "oneconn")
	single, err := dbpkg.Open(context.Background(), testkit.TestDSN(t))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, single.Close()) })
	single.SetMaxOpenConns(1)
	repo := postgres.NewRepository(single)
	handler := ingestevidence.NewHandler(repo, postgres.NewFileCoverageStore(single))
	sent := coverageOfFiles(uuid.NewString(), evidencedto.FileCoverage{FilePath: "a.go", Covered: []int{1}})
	command, err := ingestevidence.NewCommand(testTenantID.String(), run.ID().String(), []evidencedto.Evidence{sent})
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err = handler.Execute(ctx, command)

	require.NoError(t, err)
}
