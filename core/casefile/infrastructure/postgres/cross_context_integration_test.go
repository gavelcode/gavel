package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	casefilelist "github.com/usegavel/gavel/core/casefile/application/list"
	findinglist "github.com/usegavel/gavel/core/casefile/application/listfindings"
	"github.com/usegavel/gavel/core/casefile/application/listfindingsbyfile"
	"github.com/usegavel/gavel/core/casefile/infrastructure/followedbranches"
	"github.com/usegavel/gavel/core/casefile/infrastructure/gavelspaceprojects"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectkeys"
	"github.com/usegavel/gavel/core/gavelspace/application/getprojectids"
	gavelspaceagg "github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	gavelspacevo "github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/gavelspace/gavelspacetest"
	gspostgres "github.com/usegavel/gavel/core/gavelspace/infrastructure/postgres"
	"github.com/usegavel/gavel/core/project/application/getfollowedbranches"
	"github.com/usegavel/gavel/core/project/application/getkeys"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	projectpostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
	"github.com/usegavel/gavel/core/project/projecttest"
)

func TestListsFilterByGavelspaceAndNameProjectsThroughTheOtherContexts(t *testing.T) {
	database := setupDB(t)
	ctx := context.Background()
	inside := insertProjectKeyed(t, database, "inside")
	outside := insertProjectKeyed(t, database, "outside")

	gavelspace, err := gavelspaceagg.NewGavelspace(testTenantID, gavelspacetest.ID(t, "mine"))
	require.NoError(t, err)
	ref, err := gavelspacevo.NewProjectRef(inside.ID(), projecttest.TargetPattern(t, "//inside/..."))
	require.NoError(t, err)
	require.NoError(t, gavelspace.AddProject(ref, time.Now().UTC()))
	require.NoError(t, gspostgres.NewRepository(database).Save(ctx, gavelspace))

	saveCaseFileOf := func(projectID projectvo.ProjectID) string {
		caseFile := newTestCaseFile(t, projectID, "abc123", "main")
		require.NoError(t, caseFile.AddEvidence(newFindingsEvidence(t), time.Now().UTC()))
		judged := saveJudgedRun(t, database, caseFile)
		return judged.ID().String()
	}
	insideCaseFile := saveCaseFileOf(inside.ID())
	saveCaseFileOf(outside.ID())

	resolver := gavelspaceprojects.New(getprojectids.NewHandler(gspostgres.NewGavelspaceFinder(database)))
	keys := projectkeys.New(getkeys.NewHandler(projectpostgres.NewProjectFinder(database)))
	listCaseFiles := casefilelist.NewHandler(casefilepostgres.NewCaseFileFinder(database), resolver)
	listFindings := findinglist.NewHandler(casefilepostgres.NewFindingFinder(database), resolver, keys, followedbranches.New(getfollowedbranches.NewHandler(projectpostgres.NewProjectFinder(database))))
	tenantID := testTenantID.String()

	caseFilesQuery, err := casefilelist.NewQuery(tenantID, casefilelist.Criteria{Gavelspace: "mine"}, 10, 0)
	require.NoError(t, err)
	caseFiles, err := listCaseFiles.Execute(ctx, caseFilesQuery)
	require.NoError(t, err)
	assert.Equal(t, 1, caseFiles.Total)
	require.Len(t, caseFiles.Items, 1)
	assert.Equal(t, insideCaseFile, caseFiles.Items[0].ID)

	unknownQuery, err := casefilelist.NewQuery(tenantID, casefilelist.Criteria{Gavelspace: "nowhere"}, 10, 0)
	require.NoError(t, err)
	unknown, err := listCaseFiles.Execute(ctx, unknownQuery)
	require.NoError(t, err)
	assert.Zero(t, unknown.Total)
	assert.Empty(t, unknown.Items)

	findingsQuery, err := findinglist.NewQuery(tenantID, findinglist.Criteria{Gavelspace: "mine"}, 10, 0)
	require.NoError(t, err)
	findings, err := listFindings.Execute(ctx, findingsQuery)
	require.NoError(t, err)
	assert.Equal(t, 2, findings.Total)
	require.Len(t, findings.Items, 2)
	for _, item := range findings.Items {
		assert.Equal(t, "inside", item.ProjectKey)
	}

	byFileQuery, err := listfindingsbyfile.NewQuery(tenantID, insideCaseFile, "src/Foo.java")
	require.NoError(t, err)
	byFile, err := listfindingsbyfile.NewHandler(casefilepostgres.NewFindingFinder(database), keys).Execute(ctx, byFileQuery)
	require.NoError(t, err)
	require.Len(t, byFile.Findings, 1)
	assert.Equal(t, "inside", byFile.Findings[0].ProjectKey)
}
