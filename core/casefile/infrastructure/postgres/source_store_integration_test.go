package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/getsource"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	"github.com/usegavel/gavel/core/casefile/application/savesource"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

func sourcePath(t *testing.T, raw string) casefilevo.SourcePath {
	t.Helper()
	path, err := casefilevo.NewSourcePath(raw)
	require.NoError(t, err)
	return path
}

func sourceFiles(t *testing.T, contents map[string]string) []savesource.SourceFile {
	t.Helper()
	files := make([]savesource.SourceFile, 0, len(contents))
	for raw, content := range contents {
		files = append(files, savesource.SourceFile{Path: sourcePath(t, raw), Content: content})
	}
	return files
}

func savedRun(t *testing.T, connection *database.DB, commit string) casefileagg.CaseFile {
	t.Helper()
	project := insertProjectKeyed(t, connection, "project-"+commit)
	run := newTestCaseFile(t, project.ID(), commit, "main")
	require.NoError(t, postgres.NewRepository(connection).Save(context.Background(), run))
	return run
}

func TestSourceStoreKeepsTheCodeOfTheRunItWasSavedInto(t *testing.T) {
	connection := setupDB(t)
	run := savedRun(t, connection, "abc123")
	store := postgres.NewSourceStore(connection)
	ctx := context.Background()

	require.NoError(t, store.Save(ctx, testTenantID, run.ID(), sourceFiles(t, map[string]string{"src/a.go": "package a\n", "b.go": ""})))

	found, err := store.Find(ctx, testTenantID, run.ID(), sourcePath(t, "src/a.go"))
	require.NoError(t, err)
	assert.Equal(t, "package a\n", found.Content)
	assert.Nil(t, found.Coverage)
	empty, err := store.Find(ctx, testTenantID, run.ID(), sourcePath(t, "b.go"))
	require.NoError(t, err)
	assert.Empty(t, empty.Content)
}

func TestSourceStoreKeepsTheLastUploadOfAFileWithinOneRun(t *testing.T) {
	connection := setupDB(t)
	run := savedRun(t, connection, "abc123")
	store := postgres.NewSourceStore(connection)
	ctx := context.Background()
	require.NoError(t, store.Save(ctx, testTenantID, run.ID(), sourceFiles(t, map[string]string{"a.go": "old", "keep.go": "kept"})))

	require.NoError(t, store.Save(ctx, testTenantID, run.ID(), sourceFiles(t, map[string]string{"./a.go": "new"})))

	found, err := store.Find(ctx, testTenantID, run.ID(), sourcePath(t, "a.go"))
	require.NoError(t, err)
	assert.Equal(t, "new", found.Content)
	kept, err := store.Find(ctx, testTenantID, run.ID(), sourcePath(t, "keep.go"))
	require.NoError(t, err)
	assert.Equal(t, "kept", kept.Content)
}

func TestSourceStoreKeepsTheCodeOfEachRunOfTheSameCommitApart(t *testing.T) {
	connection := setupDB(t)
	project := insertTestProject(t, connection)
	first := newTestCaseFile(t, project.ID(), "samecommit", "main")
	second := newTestCaseFile(t, project.ID(), "samecommit", "main")
	repository := postgres.NewRepository(connection)
	require.NoError(t, repository.Save(context.Background(), first))
	require.NoError(t, repository.Save(context.Background(), second))
	store := postgres.NewSourceStore(connection)
	ctx := context.Background()

	require.NoError(t, store.Save(ctx, testTenantID, first.ID(), sourceFiles(t, map[string]string{"a.go": "the first judging"})))
	require.NoError(t, store.Save(ctx, testTenantID, second.ID(), sourceFiles(t, map[string]string{"a.go": "the second judging"})))

	one, err := store.Find(ctx, testTenantID, first.ID(), sourcePath(t, "a.go"))
	require.NoError(t, err)
	two, err := store.Find(ctx, testTenantID, second.ID(), sourcePath(t, "a.go"))
	require.NoError(t, err)
	assert.Equal(t, "the first judging", one.Content)
	assert.Equal(t, "the second judging", two.Content)
}

func TestSourceStoreKeepsTextThatIsNotValidUtf8AndHasNul(t *testing.T) {
	connection := setupDB(t)
	run := savedRun(t, connection, "abc123")
	store := postgres.NewSourceStore(connection)
	ctx := context.Background()
	content := "a\x00b\xffc"

	require.NoError(t, store.Save(ctx, testTenantID, run.ID(), sourceFiles(t, map[string]string{"a.bin": content})))

	found, err := store.Find(ctx, testTenantID, run.ID(), sourcePath(t, "a.bin"))
	require.NoError(t, err)
	assert.Equal(t, content, found.Content)
}

func TestSourceStoreRefusesToSaveIntoACaseFileThatDoesNotExistOrBelongsToAnotherTenant(t *testing.T) {
	connection := setupDB(t)
	run := savedRun(t, connection, "abc123")
	store := postgres.NewSourceStore(connection)
	ctx := context.Background()
	files := sourceFiles(t, map[string]string{"a.go": "x"})

	err := store.Save(ctx, testTenantID, casefilevo.NewCaseFileID(uuid.New()), files)
	require.ErrorIs(t, err, casefileagg.ErrCaseFileNotFound)
	err = store.Save(ctx, otherTenantID, run.ID(), files)
	require.ErrorIs(t, err, casefileagg.ErrCaseFileNotFound)

	_, err = store.Find(ctx, testTenantID, run.ID(), sourcePath(t, "a.go"))
	require.ErrorIs(t, err, getsource.ErrSourceNotFound)
}

func TestSourceStoreSaysWhichOfTheCaseFileAndTheFileIsMissing(t *testing.T) {
	connection := setupDB(t)
	run := savedRun(t, connection, "abc123")
	store := postgres.NewSourceStore(connection)
	ctx := context.Background()
	require.NoError(t, store.Save(ctx, testTenantID, run.ID(), sourceFiles(t, map[string]string{"a.go": "x"})))

	_, err := store.Find(ctx, testTenantID, casefilevo.NewCaseFileID(uuid.New()), sourcePath(t, "a.go"))
	require.ErrorIs(t, err, casefileagg.ErrCaseFileNotFound)
	_, err = store.Find(ctx, otherTenantID, run.ID(), sourcePath(t, "a.go"))
	require.ErrorIs(t, err, casefileagg.ErrCaseFileNotFound)
	_, err = store.Find(ctx, testTenantID, run.ID(), sourcePath(t, "missing.go"))
	require.ErrorIs(t, err, getsource.ErrSourceNotFound)
}

func TestSourceStoreAnswersTheCoverageOfTheSameRunAndFile(t *testing.T) {
	connection := setupDB(t)
	run := savedRun(t, connection, "abc123")
	other := savedRun(t, connection, "def456")
	store := postgres.NewSourceStore(connection)
	fileCoverage := postgres.NewFileCoverageStore(connection)
	ctx := context.Background()
	require.NoError(t, store.Save(ctx, testTenantID, run.ID(), sourceFiles(t, map[string]string{"a.go": "x", "b.go": "y"})))
	require.NoError(t, fileCoverage.Save(ctx, run.ID(), []ingestevidence.CoveredFile{{Path: sourcePath(t, "a.go"), Lines: coverage.NewFileLines([]int{1, 3}, []int{2})}}))
	require.NoError(t, fileCoverage.Save(ctx, other.ID(), []ingestevidence.CoveredFile{{Path: sourcePath(t, "b.go"), Lines: coverage.NewFileLines([]int{9}, nil)}}))

	withCoverage, err := store.Find(ctx, testTenantID, run.ID(), sourcePath(t, "a.go"))
	require.NoError(t, err)
	without, err := store.Find(ctx, testTenantID, run.ID(), sourcePath(t, "b.go"))
	require.NoError(t, err)

	require.NotNil(t, withCoverage.Coverage)
	assert.Equal(t, []int{1, 3}, withCoverage.Coverage.Covered)
	assert.Equal(t, []int{2}, withCoverage.Coverage.Uncovered)
	assert.Nil(t, without.Coverage)
}

func TestSourceStoreDoesNotLeaveHalfAnUploadWhenOneFileFails(t *testing.T) {
	connection := setupDB(t)
	run := savedRun(t, connection, "abc123")
	store := postgres.NewSourceStore(connection)
	ctx := context.Background()
	_, err := connection.ExecContext(ctx, `ALTER TABLE casefile_sources ADD CONSTRAINT no_z_files CHECK (file_path <> 'z.go')`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, dropErr := connection.ExecContext(context.Background(), `ALTER TABLE casefile_sources DROP CONSTRAINT no_z_files`)
		require.NoError(t, dropErr)
	})

	err = store.Save(ctx, testTenantID, run.ID(), sourceFiles(t, map[string]string{"a.go": "x", "z.go": "y"}))

	require.Error(t, err)
	_, err = store.Find(ctx, testTenantID, run.ID(), sourcePath(t, "a.go"))
	require.ErrorIs(t, err, getsource.ErrSourceNotFound)
}

func TestSourceStoreSurvivesTwoUploadsOfTheSameFilesAtOnce(t *testing.T) {
	connection := setupDB(t)
	run := savedRun(t, connection, "abc123")
	store := postgres.NewSourceStore(connection)
	ctx := context.Background()
	names := []string{"a.go", "b.go", "c.go", "d.go", "e.go"}
	upload := func(prefix string, order []string) error {
		files := make([]savesource.SourceFile, 0, len(order))
		for _, name := range order {
			files = append(files, savesource.SourceFile{Path: sourcePath(t, name), Content: prefix + name})
		}
		return store.Save(ctx, testTenantID, run.ID(), files)
	}
	reversed := make([]string, len(names))
	for index, name := range names {
		reversed[len(names)-1-index] = name
	}

	var group sync.WaitGroup
	failures := make(chan error, 40)
	for round := 0; round < 20; round++ {
		group.Add(2)
		go func() { defer group.Done(); failures <- upload("first:", names) }()
		go func() { defer group.Done(); failures <- upload("second:", reversed) }()
	}
	group.Wait()
	close(failures)

	for failure := range failures {
		require.NoError(t, failure)
	}
	found, err := store.Find(ctx, testTenantID, run.ID(), sourcePath(t, "a.go"))
	require.NoError(t, err)
	assert.Contains(t, []string{"first:a.go", "second:a.go"}, found.Content)
}

func TestSourceStoreSaysWhatItWasDoingWhenTheDatabaseIsGone(t *testing.T) {
	connection := setupDB(t)
	run := savedRun(t, connection, "abc123")
	store := postgres.NewSourceStore(connection)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	saveErr := store.Save(ctx, tenant.NewTenantID(uuid.New()), run.ID(), sourceFiles(t, map[string]string{"a.go": "x"}))
	_, findErr := store.Find(ctx, testTenantID, run.ID(), sourcePath(t, "a.go"))

	require.Error(t, saveErr)
	assert.Contains(t, saveErr.Error(), "source")
	require.Error(t, findErr)
	assert.Contains(t, findErr.Error(), "source")
}

func judgeBehindTheBack(t *testing.T, connection *database.DB, run casefileagg.CaseFile, outcome string) {
	t.Helper()
	_, err := connection.ExecContext(context.Background(), `UPDATE casefiles SET verdict_outcome = ? WHERE id = ?`, outcome, run.ID().String())
	require.NoError(t, err)
}

func TestSourceStoreKeepsTheSourceOfAJudgedRun(t *testing.T) {
	connection := setupDB(t)
	run := savedRun(t, connection, "abc123")
	store := postgres.NewSourceStore(connection)
	ctx := context.Background()
	require.NoError(t, store.Save(ctx, testTenantID, run.ID(), sourceFiles(t, map[string]string{"a.go": "judged with this"})))
	judgeBehindTheBack(t, connection, run, "pass")

	err := store.Save(ctx, testTenantID, run.ID(), sourceFiles(t, map[string]string{"a.go": "changed after", "b.go": "added after"}))

	require.ErrorIs(t, err, casefileagg.ErrAlreadyJudged)
	assert.Contains(t, err.Error(), "source of a judged run is not changed")
	found, err := store.Find(ctx, testTenantID, run.ID(), sourcePath(t, "a.go"))
	require.NoError(t, err)
	assert.Equal(t, "judged with this", found.Content)
	_, err = store.Find(ctx, testTenantID, run.ID(), sourcePath(t, "b.go"))
	require.ErrorIs(t, err, getsource.ErrSourceNotFound)
}

func TestSourceStoreTakesAnEmptyVerdictAsNotJudged(t *testing.T) {
	connection := setupDB(t)
	run := savedRun(t, connection, "abc123")
	store := postgres.NewSourceStore(connection)
	judgeBehindTheBack(t, connection, run, "")

	require.NoError(t, store.Save(context.Background(), testTenantID, run.ID(), sourceFiles(t, map[string]string{"a.go": "x"})))
}

func TestSourceStoreRefusesAnUploadThatCrossesTheVerdictBeingWritten(t *testing.T) {
	connection := setupDB(t)
	run := savedRun(t, connection, "abc123")
	store := postgres.NewSourceStore(connection)
	ctx := context.Background()
	finalizing, err := connection.BeginTx(ctx, nil)
	require.NoError(t, err)
	t.Cleanup(func() {
		if rollbackErr := finalizing.Rollback(); rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
			t.Errorf("roll back the finalize: %v", rollbackErr)
		}
	})
	_, err = finalizing.ExecContext(ctx, `UPDATE casefiles SET verdict_outcome = 'pass', version = version + 1 WHERE id = ?`, run.ID().String())
	require.NoError(t, err)

	uploaded := make(chan error, 1)
	go func() {
		uploaded <- store.Save(ctx, testTenantID, run.ID(), sourceFiles(t, map[string]string{"a.go": "too late"}))
	}()
	select {
	case early := <-uploaded:
		t.Fatalf("the upload did not wait for the verdict being written: %v", early)
	case <-time.After(500 * time.Millisecond):
	}
	require.NoError(t, finalizing.Commit())

	select {
	case err := <-uploaded:
		require.ErrorIs(t, err, casefileagg.ErrAlreadyJudged)
	case <-time.After(10 * time.Second):
		t.Fatal("the upload never answered")
	}
	_, err = store.Find(ctx, testTenantID, run.ID(), sourcePath(t, "a.go"))
	require.ErrorIs(t, err, getsource.ErrSourceNotFound)
}
