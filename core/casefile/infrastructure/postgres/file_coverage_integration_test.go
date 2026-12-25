package postgres_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
)

func TestFileCoverageStore_SaveAndFetch(t *testing.T) {
	database := setupDB(t)
	project := insertTestProject(t, database)
	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	repo := postgres.NewRepository(database)
	require.NoError(t, repo.Save(context.Background(), caseFile))

	store := postgres.NewFileCoverageStore(database)
	ctx := context.Background()

	entries := []evidencedto.FileCoverage{
		{FilePath: "src/main.go", Covered: []int{1, 3, 5}, Uncovered: []int{2, 4}},
		{FilePath: "src/util.go", Covered: []int{10, 12, 15}, Uncovered: []int{11, 13}},
	}

	err := store.Save(ctx, caseFile.ID(), entries)
	require.NoError(t, err)

	got, err := store.Find(ctx, testTenantID, caseFile.ID(), "src/main.go")
	require.NoError(t, err)
	require.True(t, got.Found)
	assert.Equal(t, []int{1, 3, 5}, got.Covered)
	assert.Equal(t, []int{2, 4}, got.Uncovered)

	got2, err := store.Find(ctx, testTenantID, caseFile.ID(), "src/util.go")
	require.NoError(t, err)
	require.True(t, got2.Found)
	assert.Equal(t, []int{10, 12, 15}, got2.Covered)
	assert.Equal(t, []int{11, 13}, got2.Uncovered)
}

func TestFileCoverageStore_FetchNonExistent(t *testing.T) {
	database := setupDB(t)
	project := insertTestProject(t, database)
	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	repo := postgres.NewRepository(database)
	require.NoError(t, repo.Save(context.Background(), caseFile))

	store := postgres.NewFileCoverageStore(database)
	ctx := context.Background()

	got, err := store.Find(ctx, testTenantID, caseFile.ID(), "nonexistent.go")
	require.NoError(t, err)
	assert.False(t, got.Found)
}

func TestFileCoverageStore_AnotherTenantsCaseFileIsLikeOneThatDoesNotExist(t *testing.T) {
	database := setupDB(t)
	project := insertTestProject(t, database)
	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	require.NoError(t, postgres.NewRepository(database).Save(context.Background(), caseFile))
	store := postgres.NewFileCoverageStore(database)
	ctx := context.Background()
	require.NoError(t, store.Save(ctx, caseFile.ID(), []evidencedto.FileCoverage{{FilePath: "src/main.go", Covered: []int{1}}}))

	own, err := store.Find(ctx, testTenantID, caseFile.ID(), "src/main.go")
	require.NoError(t, err)
	foreign, err := store.Find(ctx, otherTenantID, caseFile.ID(), "src/main.go")

	require.NoError(t, err)
	assert.True(t, own.Found)
	assert.False(t, foreign.Found)
}

func TestFileCoverageStore_SaveIdempotent(t *testing.T) {
	database := setupDB(t)
	project := insertTestProject(t, database)
	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	repo := postgres.NewRepository(database)
	require.NoError(t, repo.Save(context.Background(), caseFile))

	store := postgres.NewFileCoverageStore(database)
	ctx := context.Background()

	initial := []evidencedto.FileCoverage{
		{FilePath: "src/main.go", Covered: []int{1, 3}, Uncovered: []int{2}},
	}
	require.NoError(t, store.Save(ctx, caseFile.ID(), initial))

	updated := []evidencedto.FileCoverage{
		{FilePath: "src/main.go", Covered: []int{1, 2, 3}, Uncovered: nil},
	}
	require.NoError(t, store.Save(ctx, caseFile.ID(), updated))

	got, err := store.Find(ctx, testTenantID, caseFile.ID(), "src/main.go")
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
	require.NoError(t, store.Save(ctx, caseFile.ID(), []evidencedto.FileCoverage{{FilePath: "a.go", Covered: []int{1}, Uncovered: []int{2}}}))

	require.NoError(t, store.SaveMissing(ctx, caseFile.ID(), []evidencedto.FileCoverage{
		{FilePath: "a.go", Covered: []int{2}},
		{FilePath: "b.go", Covered: []int{5}},
	}))

	kept, err := store.Find(ctx, testTenantID, caseFile.ID(), "a.go")
	require.NoError(t, err)
	assert.Equal(t, []int{1}, kept.Covered)
	assert.Equal(t, []int{2}, kept.Uncovered)
	added, err := store.Find(ctx, testTenantID, caseFile.ID(), "b.go")
	require.NoError(t, err)
	assert.Equal(t, []int{5}, added.Covered)
}

func TestFileCoverageStore_SaveMissingWithoutEntriesDoesNothing(t *testing.T) {
	store := postgres.NewFileCoverageStore(setupDB(t))

	require.NoError(t, store.SaveMissing(context.Background(), casefilevo.NewCaseFileID(uuid.New()), nil))
}
