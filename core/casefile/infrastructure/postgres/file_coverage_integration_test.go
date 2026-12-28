package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

type storedCoverage struct {
	Found     bool
	Covered   []int
	Uncovered []int
}

func storedCoverageOf(t *testing.T, db *database.DB, caseFileID casefilevo.CaseFileID, filePath string) (storedCoverage, error) {
	t.Helper()
	var covered, uncovered string
	err := db.QueryRowContext(context.Background(),
		`SELECT covered_lines::text, uncovered_lines::text FROM casefile_file_coverage WHERE casefile_id = ? AND file_path = ?`,
		caseFileID.String(), filePath).Scan(&covered, &uncovered)
	if errors.Is(err, sql.ErrNoRows) {
		return storedCoverage{}, nil
	}
	if err != nil {
		return storedCoverage{}, fmt.Errorf("read the stored coverage of %s: %w", filePath, err)
	}
	return storedCoverage{Found: true, Covered: linesOf(t, covered), Uncovered: linesOf(t, uncovered)}, nil
}

func linesOf(t *testing.T, text string) []int {
	t.Helper()
	inner := strings.Trim(text, "{}")
	if inner == "" {
		return nil
	}
	var lines []int
	for _, part := range strings.Split(inner, ",") {
		line, err := strconv.Atoi(part)
		require.NoError(t, err)
		lines = append(lines, line)
	}
	return lines
}

func TestFileCoverageStore_SaveAndFetch(t *testing.T) {
	database := setupDB(t)
	project := insertTestProject(t, database)
	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	repo := postgres.NewRepository(database)
	require.NoError(t, repo.Save(context.Background(), caseFile))

	store := postgres.NewFileCoverageStore(database)
	ctx := context.Background()

	entries := []ingestevidence.CoveredFile{
		{Path: sourcePath(t, "src/main.go"), Covered: []int{1, 3, 5}, Uncovered: []int{2, 4}},
		{Path: sourcePath(t, "src/util.go"), Covered: []int{10, 12, 15}, Uncovered: []int{11, 13}},
	}

	err := store.Save(ctx, caseFile.ID(), entries)
	require.NoError(t, err)

	got, err := storedCoverageOf(t, database, caseFile.ID(), "src/main.go")
	require.NoError(t, err)
	require.True(t, got.Found)
	assert.Equal(t, []int{1, 3, 5}, got.Covered)
	assert.Equal(t, []int{2, 4}, got.Uncovered)

	got2, err := storedCoverageOf(t, database, caseFile.ID(), "src/util.go")
	require.NoError(t, err)
	require.True(t, got2.Found)
	assert.Equal(t, []int{10, 12, 15}, got2.Covered)
	assert.Equal(t, []int{11, 13}, got2.Uncovered)
}

func TestFileCoverageStore_SaveIdempotent(t *testing.T) {
	database := setupDB(t)
	project := insertTestProject(t, database)
	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	repo := postgres.NewRepository(database)
	require.NoError(t, repo.Save(context.Background(), caseFile))

	store := postgres.NewFileCoverageStore(database)
	ctx := context.Background()

	initial := []ingestevidence.CoveredFile{
		{Path: sourcePath(t, "src/main.go"), Covered: []int{1, 3}, Uncovered: []int{2}},
	}
	require.NoError(t, store.Save(ctx, caseFile.ID(), initial))

	updated := []ingestevidence.CoveredFile{
		{Path: sourcePath(t, "src/main.go"), Covered: []int{1, 2, 3}, Uncovered: nil},
	}
	require.NoError(t, store.Save(ctx, caseFile.ID(), updated))

	got, err := storedCoverageOf(t, database, caseFile.ID(), "src/main.go")
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, []int{1, 2, 3}, got.Covered)
	assert.Empty(t, got.Uncovered)
}

func TestFileCoverageStore_SaveEmptySlice(t *testing.T) {
	db := setupDB(t)
	store := postgres.NewFileCoverageStore(db)

	err := store.Save(context.Background(), casefilevo.NewCaseFileID(uuid.New()), nil)
	require.NoError(t, err)
}

func TestFileCoverageStore_SaveMissingKeepsTheFilesThatAreStoredAndAddsTheOthers(t *testing.T) {
	database := setupDB(t)
	project := insertTestProject(t, database)
	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	require.NoError(t, postgres.NewRepository(database).Save(context.Background(), caseFile))
	store := postgres.NewFileCoverageStore(database)
	ctx := context.Background()
	require.NoError(t, store.Save(ctx, caseFile.ID(), []ingestevidence.CoveredFile{{Path: sourcePath(t, "a.go"), Covered: []int{1}, Uncovered: []int{2}}}))

	require.NoError(t, store.SaveMissing(ctx, caseFile.ID(), []ingestevidence.CoveredFile{
		{Path: sourcePath(t, "a.go"), Covered: []int{2}},
		{Path: sourcePath(t, "b.go"), Covered: []int{5}},
	}))

	kept, err := storedCoverageOf(t, database, caseFile.ID(), "a.go")
	require.NoError(t, err)
	assert.Equal(t, []int{1}, kept.Covered)
	assert.Equal(t, []int{2}, kept.Uncovered)
	added, err := storedCoverageOf(t, database, caseFile.ID(), "b.go")
	require.NoError(t, err)
	assert.Equal(t, []int{5}, added.Covered)
}

func TestFileCoverageStore_SaveMissingWithoutEntriesDoesNothing(t *testing.T) {
	store := postgres.NewFileCoverageStore(setupDB(t))

	require.NoError(t, store.SaveMissing(context.Background(), casefilevo.NewCaseFileID(uuid.New()), nil))
}
