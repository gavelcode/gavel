package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/usegavel/gavel/core/project/projecttest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	casefilelist "github.com/usegavel/gavel/core/casefile/application/list"
	findinglist "github.com/usegavel/gavel/core/casefile/application/listfindings"
	"github.com/usegavel/gavel/core/casefile/infrastructure/followedbranches"
	"github.com/usegavel/gavel/core/casefile/infrastructure/gavelspaceprojects"
	"github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectkeys"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/project/application/gavelspace/getprojectids"
	"github.com/usegavel/gavel/core/project/application/getfollowedbranches"
	"github.com/usegavel/gavel/core/project/application/getkeys"
	gavelspaceagg "github.com/usegavel/gavel/core/project/domain/aggregates/gavelspace"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	gspostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
	projectpostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
)

func TestListsFilterByGavelspaceAndNameProjectsThroughTheOtherContexts(t *testing.T) {
	database := setupDB(t)
	ctx := context.Background()
	inside := insertProjectKeyed(t, database, "inside")
	outside := insertProjectKeyed(t, database, "outside")

	gavelspace, err := gavelspaceagg.NewGavelspace(testTenantID, projecttest.GavelspaceID(t, "mine"), time.Now().UTC())
	require.NoError(t, err)
	require.NoError(t, gavelspace.Register(inside.ID(), time.Now().UTC()))
	require.NoError(t, gspostgres.NewGavelspaceRepository(database).Save(ctx, gavelspace))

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
	listCaseFiles := casefilelist.NewHandler(casefilepostgres.NewCaseFileFinder(database), resolver, memory.LocalRegistry{}, keys)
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
	_, err = listCaseFiles.Execute(ctx, unknownQuery)
	require.Error(t, err)
	assert.Equal(t, failure.NotFound, failure.Of(err))

	findingsQuery, err := findinglist.NewQuery(tenantID, findinglist.Criteria{Gavelspace: "mine"}, 10, 0)
	require.NoError(t, err)
	findings, err := listFindings.Execute(ctx, findingsQuery)
	require.NoError(t, err)
	assert.Equal(t, 2, findings.Total)
	require.Len(t, findings.Items, 2)
	for _, item := range findings.Items {
		assert.Equal(t, "inside", item.ProjectKey)
	}

	unknownFindingsQuery, err := findinglist.NewQuery(tenantID, findinglist.Criteria{Gavelspace: "nowhere"}, 10, 0)
	require.NoError(t, err)
	_, err = listFindings.Execute(ctx, unknownFindingsQuery)
	require.Error(t, err)
	assert.Equal(t, failure.NotFound, failure.Of(err))
}
