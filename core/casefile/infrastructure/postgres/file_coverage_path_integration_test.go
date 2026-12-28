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
)

func TestTheCoverageOfAFileIsStoredAndReadUnderOnePath(t *testing.T) {
	connection := setupDB(t)
	run := savedRun(t, connection, "abc123")
	ctx := context.Background()
	require.NoError(t, postgres.NewSourceStore(connection).Save(ctx, testTenantID, run.ID(), sourceFiles(t, map[string]string{"src/a.go": "x"})))
	sent := evidencedto.Evidence{
		ID: uuid.NewString(), Subtype: "coverage", Source: "lcov", CollectedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		Coverage: &evidencedto.Coverage{TotalLines: 2, CoveredLines: 1, ByFile: []evidencedto.FileCoverage{{FilePath: "./src/a.go", Covered: []int{1}, Uncovered: []int{2}}}},
	}
	command, err := ingestevidence.NewCommand(testTenantID.String(), run.ID().String(), []evidencedto.Evidence{sent})
	require.NoError(t, err)

	_, err = ingestevidence.NewHandler(postgres.NewRepository(connection), postgres.NewFileCoverageStore(connection)).Execute(ctx, command)
	require.NoError(t, err)

	found, err := postgres.NewSourceStore(connection).Find(ctx, testTenantID, run.ID(), sourcePath(t, "src/a.go"))
	require.NoError(t, err)
	require.NotNil(t, found.Coverage)
	assert.Equal(t, []int{1}, found.Coverage.Covered)
	assert.Equal(t, []int{2}, found.Coverage.Uncovered)
	stored, err := storedCoverageOf(t, connection, run.ID(), "./src/a.go")
	require.NoError(t, err)
	assert.False(t, stored.Found)
}

func TestTwoCoverageEvidencesOfARunKeepTheLinesEitherOfThemCovers(t *testing.T) {
	connection := setupDB(t)
	run := savedRun(t, connection, "abc123")
	ctx := context.Background()
	sent := func(covered, uncovered []int) evidencedto.Evidence {
		return evidencedto.Evidence{
			ID: uuid.NewString(), Subtype: "coverage", Source: "lcov", CollectedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			Coverage: &evidencedto.Coverage{TotalLines: 2, CoveredLines: 1, ByFile: []evidencedto.FileCoverage{{FilePath: "a.go", Covered: covered, Uncovered: uncovered}}},
		}
	}
	handler := ingestevidence.NewHandler(postgres.NewRepository(connection), postgres.NewFileCoverageStore(connection))
	for _, evidence := range []evidencedto.Evidence{sent([]int{1}, []int{2}), sent([]int{2}, []int{1})} {
		command, err := ingestevidence.NewCommand(testTenantID.String(), run.ID().String(), []evidencedto.Evidence{evidence})
		require.NoError(t, err)
		_, err = handler.Execute(ctx, command)
		require.NoError(t, err)
	}

	stored, err := storedCoverageOf(t, connection, run.ID(), "a.go")
	require.NoError(t, err)
	assert.Equal(t, []int{1, 2}, stored.Covered)
	assert.Empty(t, stored.Uncovered)
}
