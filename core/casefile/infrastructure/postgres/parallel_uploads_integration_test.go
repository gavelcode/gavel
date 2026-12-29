package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
)

func TestParallelUploadsToOneCaseFileAreAllKept(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewRepository(testDB)
	ctx := context.Background()
	caseFile := newTestCaseFile(t, project.ID(), "parallel", "main")
	require.NoError(t, repo.Save(ctx, caseFile))
	handler := ingestevidence.NewHandler(repo, ingestevidence.DiscardedFileCoverage{})

	const uploads = 16
	failures := make([]error, uploads)
	var running sync.WaitGroup
	for upload := range uploads {
		command, err := ingestevidence.NewCommand(testTenantID.String(), caseFile.ID().String(), []evidencedto.Evidence{{
			Subtype: "code_quality", Source: "tool", CollectedAt: time.Now().UTC(),
			Findings: []evidencedto.Finding{{
				Tool: "tool", RuleID: "rule", Severity: "error", FilePath: "main.go", Message: "message",
				FingerprintID: fmt.Sprintf("fingerprint-%d", upload),
			}},
		}})
		require.NoError(t, err)
		running.Go(func() { _, failures[upload] = handler.Execute(ctx, command) })
	}
	running.Wait()

	for upload, failure := range failures {
		require.NoError(t, failure, "upload %d", upload)
	}
	stored, err := repo.FindByID(ctx, testTenantID, caseFile.ID())
	require.NoError(t, err)
	assert.Len(t, stored.Evidences(), uploads)
	detail, err := casefilepostgres.NewCaseFileFinder(testDB).GetByID(ctx, testTenantID, caseFile.ID())
	require.NoError(t, err)
	assert.Equal(t, uploads, *detail.TotalFindings)
}

type failingFileCoverage struct {
	stored   *casefilepostgres.FileCoverageStore
	failures int
	saved    int
}

func (f *failingFileCoverage) Save(context.Context, casefilevo.CaseFileID, []ingestevidence.CoveredFile) error {
	if f.failures > 0 {
		f.failures--
		return errors.New("the files could not be stored")
	}
	f.saved++
	return nil
}

func (f *failingFileCoverage) Within(ctx context.Context, work func(ctx context.Context) error) error {
	if err := f.stored.Within(ctx, work); err != nil {
		return fmt.Errorf("within the stored file coverage: %w", err)
	}
	return nil
}

func TestSendingTheSameIdAgainAfterItsFileCoverageFailedKeepsOneEvidence(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewRepository(testDB)
	ctx := context.Background()
	caseFile := newTestCaseFile(t, project.ID(), "failing", "main")
	require.NoError(t, repo.Save(ctx, caseFile))
	files := &failingFileCoverage{stored: casefilepostgres.NewFileCoverageStore(testDB), failures: 1}
	handler := ingestevidence.NewHandler(repo, files)
	sent := evidencedto.Evidence{
		ID: uuid.NewString(), Subtype: "coverage", Source: "lcov", CollectedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		Coverage: &evidencedto.Coverage{TotalLines: 10, CoveredLines: 5, ByFile: []evidencedto.FileCoverage{{FilePath: "a.go", Covered: []int{1}, Uncovered: []int{2}}}},
	}
	command, err := ingestevidence.NewCommand(testTenantID.String(), caseFile.ID().String(), []evidencedto.Evidence{sent})
	require.NoError(t, err)

	_, err = handler.Execute(ctx, command)
	require.Error(t, err)
	_, err = handler.Execute(ctx, command)
	require.NoError(t, err)

	stored, err := repo.FindByID(ctx, testTenantID, caseFile.ID())
	require.NoError(t, err)
	assert.Len(t, stored.Evidences(), 1)
	assert.Equal(t, 1, files.saved)
}
