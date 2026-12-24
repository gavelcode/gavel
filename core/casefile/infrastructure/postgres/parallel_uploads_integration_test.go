package postgres_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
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
	assert.Equal(t, uploads, detail.TotalFindings)
}
