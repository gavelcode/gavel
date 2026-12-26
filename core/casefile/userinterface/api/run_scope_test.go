package api_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
)

func TestCreateCaseFile_KeepsTheScopeTheRunSays(t *testing.T) {
	handler, caseFiles, projects := newMutationHandler(t)
	project := seedProject(t, projects)
	excludes := []string{"//backend/legacy/..."}

	resp, err := handler.CreateCaseFile(authContext(), gen.CreateCaseFileRequestObject{Body: &gen.CreateCaseFileRequest{
		ProjectId: httpx.ParseUUIDOrZero(project.ID().String()), CommitSha: "abc123", Branch: "main",
		Scope: &gen.RunScope{Pattern: "//backend/...", Excludes: &excludes},
	}})

	require.NoError(t, err)
	created, ok := resp.(gen.CreateCaseFile201JSONResponse)
	require.True(t, ok, "expected 201, got %T", resp)
	id, err := casefilevo.ParseCaseFileID(created.CaseFileId.String())
	require.NoError(t, err)
	stored, err := caseFiles.FindByID(context.Background(), project.TenantID(), id)
	require.NoError(t, err)
	scope, looked := stored.Scope()
	require.True(t, looked)
	assert.Equal(t, "//backend/...", scope.Pattern().String())
	assert.Equal(t, "//backend/legacy/...", scope.Excludes()[0].String())
}

func TestCreateCaseFile_RefusesAScopeThatIsNotAPattern(t *testing.T) {
	handler, _, projects := newMutationHandler(t)
	project := seedProject(t, projects)

	resp, err := handler.CreateCaseFile(authContext(), gen.CreateCaseFileRequestObject{Body: &gen.CreateCaseFileRequest{
		ProjectId: httpx.ParseUUIDOrZero(project.ID().String()), CommitSha: "abc123", Branch: "main",
		Scope: &gen.RunScope{Pattern: "backend"},
	}})

	require.NoError(t, err)
	assert.IsType(t, gen.CreateCaseFile400JSONResponse{}, resp)
}
