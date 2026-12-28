package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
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
		{Path: sourcePath(t, "src/main.go"), Lines: fileLines(t, []int{1, 3, 5}, []int{2, 4})},
		{Path: sourcePath(t, "src/util.go"), Lines: fileLines(t, []int{10, 12, 15}, []int{11, 13})},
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
		{Path: sourcePath(t, "src/main.go"), Lines: fileLines(t, []int{1, 3}, []int{2})},
	}
	require.NoError(t, store.Save(ctx, caseFile.ID(), initial))

	updated := []ingestevidence.CoveredFile{
		{Path: sourcePath(t, "src/main.go"), Lines: fileLines(t, []int{1, 2, 3}, nil)},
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
	require.NoError(t, store.Save(ctx, caseFile.ID(), []ingestevidence.CoveredFile{{Path: sourcePath(t, "a.go"), Lines: fileLines(t, []int{1}, []int{2})}}))

	require.NoError(t, store.SaveMissing(ctx, caseFile.ID(), []ingestevidence.CoveredFile{
		{Path: sourcePath(t, "a.go"), Lines: fileLines(t, []int{2}, nil)},
		{Path: sourcePath(t, "b.go"), Lines: fileLines(t, []int{5}, nil)},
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

func fileLines(t *testing.T, covered, uncovered []int) coverage.FileLines {
	t.Helper()
	lines, err := coverage.NewFileLines(covered, uncovered)
	require.NoError(t, err)
	return lines
}

func coveredFile(t *testing.T, path string, covered, uncovered []int) ingestevidence.CoveredFile {
	t.Helper()
	return ingestevidence.CoveredFile{Path: sourcePath(t, path), Lines: fileLines(t, covered, uncovered)}
}

func TestFileCoverageStore_TwoCoveragesOfAFileCoverTheLinesAnyOfThemCovers(t *testing.T) {
	database := setupDB(t)
	run := savedRun(t, database, "abc123")
	store := postgres.NewFileCoverageStore(database)
	ctx := context.Background()
	require.NoError(t, store.Save(ctx, run.ID(), []ingestevidence.CoveredFile{coveredFile(t, "a.go", []int{1}, []int{2, 3})}))

	require.NoError(t, store.Save(ctx, run.ID(), []ingestevidence.CoveredFile{coveredFile(t, "a.go", []int{2}, []int{1, 3, 4})}))

	got, err := storedCoverageOf(t, database, run.ID(), "a.go")
	require.NoError(t, err)
	assert.Equal(t, []int{1, 2}, got.Covered)
	assert.Equal(t, []int{3, 4}, got.Uncovered)
}

func TestFileCoverageStore_SavingTheSameCoverageAgainChangesNothing(t *testing.T) {
	database := setupDB(t)
	run := savedRun(t, database, "abc123")
	store := postgres.NewFileCoverageStore(database)
	ctx := context.Background()
	entries := []ingestevidence.CoveredFile{coveredFile(t, "a.go", []int{1, 4}, []int{2, 3})}
	require.NoError(t, store.Save(ctx, run.ID(), entries))
	before, err := storedCoverageOf(t, database, run.ID(), "a.go")
	require.NoError(t, err)

	require.NoError(t, store.Save(ctx, run.ID(), entries))

	after, err := storedCoverageOf(t, database, run.ID(), "a.go")
	require.NoError(t, err)
	assert.Equal(t, before, after)
}

func TestFileCoverageStore_TwoEntriesOfTheSameFileInOneSaveAreMerged(t *testing.T) {
	database := setupDB(t)
	run := savedRun(t, database, "abc123")
	store := postgres.NewFileCoverageStore(database)

	require.NoError(t, store.Save(context.Background(), run.ID(), []ingestevidence.CoveredFile{
		coveredFile(t, "a.go", []int{1}, []int{2}),
		coveredFile(t, "./a.go", []int{2}, []int{3}),
	}))

	got, err := storedCoverageOf(t, database, run.ID(), "a.go")
	require.NoError(t, err)
	assert.Equal(t, []int{1, 2}, got.Covered)
	assert.Equal(t, []int{3}, got.Uncovered)
}

func TestFileCoverageStore_TwoRequestsAtTheSameTimeDoNotLoseALine(t *testing.T) {
	database := setupDB(t)
	run := savedRun(t, database, "abc123")
	store := postgres.NewFileCoverageStore(database)
	ctx := context.Background()
	const requests = 12
	var group sync.WaitGroup
	errs := make(chan error, requests)
	for line := 1; line <= requests; line++ {
		group.Add(1)
		go func() {
			defer group.Done()
			errs <- store.Save(ctx, run.ID(), []ingestevidence.CoveredFile{
				coveredFile(t, "a.go", []int{line}, []int{100}),
				coveredFile(t, "b.go", []int{line}, nil),
			})
		}()
	}
	group.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}

	all := make([]int, 0, requests)
	for line := 1; line <= requests; line++ {
		all = append(all, line)
	}
	for _, file := range []string{"a.go", "b.go"} {
		got, err := storedCoverageOf(t, database, run.ID(), file)
		require.NoError(t, err)
		assert.Equal(t, all, got.Covered, file)
	}
}

func xminOf(t *testing.T, db *database.DB, caseFileID casefilevo.CaseFileID, path string) string {
	t.Helper()
	var xmin string
	require.NoError(t, db.QueryRowContext(context.Background(),
		`SELECT xmin::text FROM casefile_file_coverage WHERE casefile_id = ? AND file_path = ?`, caseFileID.String(), path).Scan(&xmin))
	return xmin
}

func TestFileCoverageStore_AFirstUploadCostsOneStatementPerFile(t *testing.T) {
	counted, statements := countedDatabase(t)
	setupDB(t)
	run := savedRun(t, counted, "abc123")
	const files = 100
	entries := make([]ingestevidence.CoveredFile, 0, files)
	for index := 0; index < files; index++ {
		entries = append(entries, coveredFile(t, fmt.Sprintf("src/f%03d.go", index), []int{1, 2}, []int{3}))
	}
	store := postgres.NewFileCoverageStore(counted)
	before := statements.Load()

	require.NoError(t, store.Save(context.Background(), run.ID(), entries))

	assert.Equal(t, int64(files), statements.Load()-before)
}

func TestFileCoverageStore_SendingTheSameCoverageAgainWritesNothing(t *testing.T) {
	database := setupDB(t)
	run := savedRun(t, database, "abc123")
	store := postgres.NewFileCoverageStore(database)
	ctx := context.Background()
	entries := []ingestevidence.CoveredFile{coveredFile(t, "a.go", []int{1}, []int{2})}
	require.NoError(t, store.Save(ctx, run.ID(), entries))
	before := xminOf(t, database, run.ID(), "a.go")

	require.NoError(t, store.Save(ctx, run.ID(), entries))
	require.NoError(t, store.Save(ctx, run.ID(), []ingestevidence.CoveredFile{coveredFile(t, "a.go", nil, []int{2})}))

	assert.Equal(t, before, xminOf(t, database, run.ID(), "a.go"))
}

func TestFileCoverageStore_TheSamePathFiftyTimesInOneSaveKeepsEveryLine(t *testing.T) {
	database := setupDB(t)
	run := savedRun(t, database, "abc123")
	entries := make([]ingestevidence.CoveredFile, 0, 50)
	for line := 1; line <= 50; line++ {
		entries = append(entries, coveredFile(t, "a.go", []int{line}, nil))
	}

	require.NoError(t, postgres.NewFileCoverageStore(database).Save(context.Background(), run.ID(), entries))

	got, err := storedCoverageOf(t, database, run.ID(), "a.go")
	require.NoError(t, err)
	assert.Len(t, got.Covered, 50)
}
