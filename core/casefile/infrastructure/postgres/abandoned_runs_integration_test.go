package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	casefilelist "github.com/usegavel/gavel/core/casefile/application/list"
	casefilememory "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectpolicy"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	projectpostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
)

func TestAbandonedRunDisappearsFromTheListWhenTheProjectOpensAnother(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	caseFiles := casefilepostgres.NewRepository(testDB)
	policies := projectpolicy.NewTranslator(getpolicy.NewHandler(projectpostgres.NewPolicyFinder(testDB)))
	open := createcasefile.NewHandler(caseFiles, policies, casefilememory.LocalRegistry{})
	finder := casefilepostgres.NewCaseFileFinder(testDB)
	ctx := context.Background()
	opening := func(commit string) createcasefile.Command {
		cmd, err := createcasefile.NewCommand(testTenantID.String(), project.ID().String(), commit, "main", time.Now().UTC())
		require.NoError(t, err)
		return cmd
	}
	abandoned, err := open.Execute(ctx, opening("old-commit"))
	require.NoError(t, err)
	recent, err := open.Execute(ctx, opening("recent-commit"))
	require.NoError(t, err)
	_, err = testDB.ExecContext(ctx, "UPDATE casefiles SET created_at = ? WHERE id = ?",
		time.Now().UTC().Add(-25*time.Hour).Format("2006-01-02T15:04:05Z"), abandoned.CaseFileID)
	require.NoError(t, err)

	opened, err := open.Execute(ctx, opening("new-commit"))
	require.NoError(t, err)

	items, total, err := finder.List(ctx, testTenantID, casefilelist.Filters{ProjectID: project.ID()}, 10, 0)
	require.NoError(t, err)
	listed := make([]string, 0, len(items))
	for _, item := range items {
		listed = append(listed, item.ID)
	}
	assert.Equal(t, 2, total)
	assert.ElementsMatch(t, []string{recent.CaseFileID, opened.CaseFileID}, listed)
}
