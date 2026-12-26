package v1integration_test

import (
	"context"
	"errors"

	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
)

var _ gen.StrictServerInterface = failingServer{}

type failingServer struct{}

var errSecretStorage = errors.New(`pq: relation "secret_table" does not exist at /srv/gavel/internal/storage.go:42`)

func (failingServer) CreateUser(context.Context, gen.CreateUserRequestObject) (gen.CreateUserResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) ListUsers(context.Context, gen.ListUsersRequestObject) (gen.ListUsersResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) UpdateUser(context.Context, gen.UpdateUserRequestObject) (gen.UpdateUserResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) SetUserPassword(context.Context, gen.SetUserPasswordRequestObject) (gen.SetUserPasswordResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) ListUserTokens(context.Context, gen.ListUserTokensRequestObject) (gen.ListUserTokensResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) RevokeUserTokens(context.Context, gen.RevokeUserTokensRequestObject) (gen.RevokeUserTokensResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) ListCaseFiles(context.Context, gen.ListCaseFilesRequestObject) (gen.ListCaseFilesResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) CreateCaseFile(context.Context, gen.CreateCaseFileRequestObject) (gen.CreateCaseFileResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) GetCaseFile(context.Context, gen.GetCaseFileRequestObject) (gen.GetCaseFileResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) IngestCaseFileEvidence(context.Context, gen.IngestCaseFileEvidenceRequestObject) (gen.IngestCaseFileEvidenceResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) FinalizeCaseFile(context.Context, gen.FinalizeCaseFileRequestObject) (gen.FinalizeCaseFileResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) ListFindings(context.Context, gen.ListFindingsRequestObject) (gen.ListFindingsResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) GetFindingsHistory(context.Context, gen.GetFindingsHistoryRequestObject) (gen.GetFindingsHistoryResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) ListGavelspaces(context.Context, gen.ListGavelspacesRequestObject) (gen.ListGavelspacesResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) CreateGavelspace(context.Context, gen.CreateGavelspaceRequestObject) (gen.CreateGavelspaceResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) GetGavelspace(context.Context, gen.GetGavelspaceRequestObject) (gen.GetGavelspaceResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) DeleteGavelspace(context.Context, gen.DeleteGavelspaceRequestObject) (gen.DeleteGavelspaceResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) DeclareGavelspace(context.Context, gen.DeclareGavelspaceRequestObject) (gen.DeclareGavelspaceResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) RegisterGavelspaceProject(context.Context, gen.RegisterGavelspaceProjectRequestObject) (gen.RegisterGavelspaceProjectResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) RemoveGavelspaceProject(context.Context, gen.RemoveGavelspaceProjectRequestObject) (gen.RemoveGavelspaceProjectResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) GetHealth(context.Context, gen.GetHealthRequestObject) (gen.GetHealthResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) GetMe(context.Context, gen.GetMeRequestObject) (gen.GetMeResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) ChangeMyPassword(context.Context, gen.ChangeMyPasswordRequestObject) (gen.ChangeMyPasswordResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) ListMyTokens(context.Context, gen.ListMyTokensRequestObject) (gen.ListMyTokensResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) CreateMyToken(context.Context, gen.CreateMyTokenRequestObject) (gen.CreateMyTokenResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) DeleteMyToken(context.Context, gen.DeleteMyTokenRequestObject) (gen.DeleteMyTokenResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) ListPleadings(context.Context, gen.ListPleadingsRequestObject) (gen.ListPleadingsResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) GetPleading(context.Context, gen.GetPleadingRequestObject) (gen.GetPleadingResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) ResolvePleading(context.Context, gen.ResolvePleadingRequestObject) (gen.ResolvePleadingResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) ListProjects(context.Context, gen.ListProjectsRequestObject) (gen.ListProjectsResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) CreateProject(context.Context, gen.CreateProjectRequestObject) (gen.CreateProjectResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) GetProject(context.Context, gen.GetProjectRequestObject) (gen.GetProjectResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) GetProjectBaseline(context.Context, gen.GetProjectBaselineRequestObject) (gen.GetProjectBaselineResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) ListProjectCaseFiles(context.Context, gen.ListProjectCaseFilesRequestObject) (gen.ListProjectCaseFilesResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) UpdateProjectDefaultBranch(context.Context, gen.UpdateProjectDefaultBranchRequestObject) (gen.UpdateProjectDefaultBranchResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) UpdateProjectLanguages(context.Context, gen.UpdateProjectLanguagesRequestObject) (gen.UpdateProjectLanguagesResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) ListProjectPleadings(context.Context, gen.ListProjectPleadingsRequestObject) (gen.ListProjectPleadingsResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) FileProjectPleading(context.Context, gen.FileProjectPleadingRequestObject) (gen.FileProjectPleadingResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) AdoptProjectQualityGate(context.Context, gen.AdoptProjectQualityGateRequestObject) (gen.AdoptProjectQualityGateResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) UpdateProjectQualityGate(context.Context, gen.UpdateProjectQualityGateRequestObject) (gen.UpdateProjectQualityGateResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) GetProjectSource(context.Context, gen.GetProjectSourceRequestObject) (gen.GetProjectSourceResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) UploadProjectSource(context.Context, gen.UploadProjectSourceRequestObject) (gen.UploadProjectSourceResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) Search(context.Context, gen.SearchRequestObject) (gen.SearchResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) CreateSession(context.Context, gen.CreateSessionRequestObject) (gen.CreateSessionResponseObject, error) {
	return nil, errSecretStorage
}

func (failingServer) DeleteCurrentSession(context.Context, gen.DeleteCurrentSessionRequestObject) (gen.DeleteCurrentSessionResponseObject, error) {
	return nil, errSecretStorage
}

type failingServerOfReason struct {
	failingServer
	err error
}

func (s failingServerOfReason) ListGavelspaces(context.Context, gen.ListGavelspacesRequestObject) (gen.ListGavelspacesResponseObject, error) {
	return nil, s.err
}
