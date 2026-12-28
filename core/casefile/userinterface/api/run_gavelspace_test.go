package api_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/checkgavelspace"
	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	"github.com/usegavel/gavel/core/casefile/application/getbaseline"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilebaseline "github.com/usegavel/gavel/core/casefile/infrastructure/baselinefinder"
	memcf "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	casefile "github.com/usegavel/gavel/core/casefile/userinterface/api"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	memproject "github.com/usegavel/gavel/core/project/infrastructure/memory"
)

type fakeOwners struct {
	owner string
	err   error
}

func (f fakeOwners) OwnerOf(context.Context, tenant.TenantID, projectvo.ProjectID) (string, bool, error) {
	return f.owner, f.owner != "", f.err
}

type namedProject struct{ key string }

func (n namedProject) KeysOf(_ context.Context, _ tenant.TenantID, ids []projectvo.ProjectID) (map[string]string, error) {
	keys := make(map[string]string, len(ids))
	for _, id := range ids {
		keys[id.String()] = n.key
	}
	return keys, nil
}

type countingSaves struct {
	*memcf.CaseFileRepository
	saved int
}

func (c *countingSaves) Save(ctx context.Context, caseFile casefileagg.CaseFile) error {
	c.saved++
	if err := c.CaseFileRepository.Save(ctx, caseFile); err != nil {
		return fmt.Errorf("save: %w", err)
	}
	return nil
}

func gavelspaceHandler(t *testing.T, owners fakeOwners) (*casefile.Handler, *countingSaves, string) {
	t.Helper()
	caseFiles := &countingSaves{CaseFileRepository: memcf.NewCaseFileRepository()}
	projects := memproject.NewProjectRepository()
	project := seedProject(t, projects)
	check := checkgavelspace.NewHandler(owners, namedProject{key: "core"})
	handler := casefile.New(casefile.Deps{
		CreateCaseFile: createcasefile.NewHandler(caseFiles, judgingPolicies(projects), check),
		GetBaseline:    getbaseline.NewHandler(judgingPolicies(projects), casefilebaseline.New(memcf.NewBaselineRepository()), &fakeProjectIDs{id: project.ID().String()}, check),
	})
	return handler, caseFiles, project.ID().String()
}

func opening(projectID, gavelspace string) gen.CreateCaseFileRequestObject {
	request := gen.CreateCaseFileRequest{ProjectId: httpx.ParseUUIDOrZero(projectID), CommitSha: "abc123", Branch: "main"}
	if gavelspace != "" {
		request.Gavelspace = &gavelspace
	}
	return gen.CreateCaseFileRequestObject{Body: &request}
}

func TestCreateCaseFile_AProjectOfAnotherGavelspaceIsRefusedAndNothingIsStored(t *testing.T) {
	handler, caseFiles, projectID := gavelspaceHandler(t, fakeOwners{owner: "shop"})

	resp, err := handler.CreateCaseFile(authContext(), opening(projectID, "store"))

	require.NoError(t, err)
	conflict, ok := resp.(gen.CreateCaseFile409JSONResponse)
	require.True(t, ok, "expected 409, got %T", resp)
	assert.Contains(t, conflict.Title, "the project core of this organization belongs to the gavelspace shop")
	assert.Equal(t, 0, caseFiles.saved)
}

func TestCreateCaseFile_TheGavelspaceItBelongsToOrNoneOrNoneNamedIsAccepted(t *testing.T) {
	cases := map[string]struct {
		owner      string
		gavelspace string
	}{
		"the same gavelspace":       {owner: "shop", gavelspace: "shop"},
		"a project of none":         {owner: "", gavelspace: "shop"},
		"an older CLI says nothing": {owner: "shop", gavelspace: ""},
	}
	for name, each := range cases {
		t.Run(name, func(t *testing.T) {
			handler, _, projectID := gavelspaceHandler(t, fakeOwners{owner: each.owner})

			resp, err := handler.CreateCaseFile(authContext(), opening(projectID, each.gavelspace))

			require.NoError(t, err)
			assert.IsType(t, gen.CreateCaseFile201JSONResponse{}, resp)
		})
	}
}

func TestCreateCaseFile_WhenItCannotTellWhoOwnsTheProjectItDoesNotOpenTheRun(t *testing.T) {
	handler, caseFiles, projectID := gavelspaceHandler(t, fakeOwners{err: errors.New("store down")})

	_, err := handler.CreateCaseFile(authContext(), opening(projectID, "shop"))

	require.ErrorContains(t, err, "store down")
	assert.Equal(t, 0, caseFiles.saved)
}

func TestGetProjectBaseline_AProjectOfAnotherGavelspaceIsRefused(t *testing.T) {
	handler, _, _ := gavelspaceHandler(t, fakeOwners{owner: "shop"})
	named := "store"

	resp, err := handler.GetProjectBaseline(authContext(), gen.GetProjectBaselineRequestObject{Key: "core", Params: gen.GetProjectBaselineParams{Gavelspace: &named}})

	require.NoError(t, err)
	conflict, ok := resp.(gen.GetProjectBaseline409JSONResponse)
	require.True(t, ok, "expected 409, got %T", resp)
	assert.Contains(t, conflict.Title, "belongs to the gavelspace shop")
}

func TestGetProjectBaseline_WithoutAGavelspaceOrOfTheSameOneItIsRead(t *testing.T) {
	handler, _, _ := gavelspaceHandler(t, fakeOwners{owner: "shop"})
	same := "shop"

	for _, params := range []gen.GetProjectBaselineParams{{}, {Gavelspace: &same}} {
		resp, err := handler.GetProjectBaseline(authContext(), gen.GetProjectBaselineRequestObject{Key: "core", Params: params})

		require.NoError(t, err)
		assert.IsType(t, gen.GetProjectBaseline200JSONResponse{}, resp)
	}
}

func TestCreateCaseFile_ABlankGavelspaceIsABadRequestAndNothingIsStored(t *testing.T) {
	handler, caseFiles, projectID := gavelspaceHandler(t, fakeOwners{})

	resp, err := handler.CreateCaseFile(authContext(), opening(projectID, "   "))

	require.NoError(t, err)
	assert.IsType(t, gen.CreateCaseFile400JSONResponse{}, resp)
	assert.Equal(t, 0, caseFiles.saved)
}
