package api

import (
	"context"
	"fmt"
	"net/http"

	"github.com/usegavel/gavel/core/platform/application/apperr"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
	auth "github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
	"github.com/usegavel/gavel/core/project/application/adoptinitialgate"
	projectcreate "github.com/usegavel/gavel/core/project/application/create"
	projectgetbykey "github.com/usegavel/gavel/core/project/application/getbykey"
	projectlist "github.com/usegavel/gavel/core/project/application/list"
	"github.com/usegavel/gavel/core/project/application/updatedefaultbranch"
	updatelanguages "github.com/usegavel/gavel/core/project/application/updatelanguages"
	updatequalitygate "github.com/usegavel/gavel/core/project/application/updatequalitygate"
)

const (
	missingRules        = "rules is required: send [] to remove the gate"
	missingInitialRules = "rules is required: an initial gate needs at least one rule"
)

type Deps struct {
	ListProjects               *projectlist.Handler
	CreateProject              *projectcreate.Handler
	GetProject                 *projectgetbykey.Handler
	UpdateProjectLanguages     *updatelanguages.Handler
	UpdateProjectQualityGate   *updatequalitygate.Handler
	AdoptProjectQualityGate    *adoptinitialgate.Handler
	UpdateProjectDefaultBranch *updatedefaultbranch.Handler
}

type Handler struct {
	deps Deps
}

func New(deps Deps) *Handler {
	return &Handler{deps: deps}
}

func (h *Handler) ListProjects(ctx context.Context, req gen.ListProjectsRequestObject) (gen.ListProjectsResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.ListProjects401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}

	limit, offset, cursorErr := httpx.PageFromCursor(req.Params.Limit, req.Params.Cursor)
	if cursorErr != nil {
		return gen.ListProjects400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(cursorErr))}, nil
	}

	q, err := projectlist.NewQuery(principal.TenantID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list the projects query: %w", err)
	}
	res, err := h.deps.ListProjects.Execute(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list the projects: %w", err)
	}

	items := make([]gen.Project, 0, len(res.Items))
	for _, p := range res.Items {
		items = append(items, projectFromSummary(p))
	}
	return gen.ListProjects200JSONResponse{Items: items, NextCursor: httpx.NextCursor(offset+len(items), res.Total)}, nil
}

func (h *Handler) CreateProject(ctx context.Context, req gen.CreateProjectRequestObject) (gen.CreateProjectResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.CreateProject401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}
	if req.Body == nil {
		return gen.CreateProject400JSONResponse{BadRequestJSONResponse: httpx.BadRequest("missing body")}, nil
	}
	var createOpts []projectcreate.Option
	if req.Body.TargetPattern != nil {
		createOpts = append(createOpts, projectcreate.WithTargetPattern(*req.Body.TargetPattern))
	}
	if req.Body.DefaultBranch != nil {
		createOpts = append(createOpts, projectcreate.WithDefaultBranch(*req.Body.DefaultBranch))
	}
	cmd, err := projectcreate.NewCommand(principal.TenantID, req.Body.Key, req.Body.Name, createOpts...)
	if err != nil {
		return gen.CreateProject400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
	}
	res, err := h.deps.CreateProject.Execute(ctx, cmd)
	if err != nil {
		switch apperr.Of(err) {
		case apperr.Conflict:
			return gen.CreateProject409JSONResponse(httpx.NewProblem(http.StatusConflict, httpx.Reason(err))), nil
		case apperr.Validation:
			return gen.CreateProject400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
		default:
			return nil, fmt.Errorf("create the project: %w", err)
		}
	}
	return gen.CreateProject201JSONResponse{ProjectId: httpx.ParseUUIDOrZero(res.ProjectID)}, nil
}

func (h *Handler) GetProject(ctx context.Context, req gen.GetProjectRequestObject) (gen.GetProjectResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.GetProject401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}
	detail, err := h.fetchProjectDetail(ctx, principal.TenantID, string(req.Key))
	if err != nil {
		if apperr.Of(err) == apperr.NotFound {
			return gen.GetProject404JSONResponse{NotFoundJSONResponse: httpx.NotFound("project not found")}, nil
		}
		return nil, err
	}
	return gen.GetProject200JSONResponse(ProjectDetailFromView(detail)), nil
}

func (h *Handler) UpdateProjectQualityGate(ctx context.Context, req gen.UpdateProjectQualityGateRequestObject) (gen.UpdateProjectQualityGateResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.UpdateProjectQualityGate401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}
	if req.Body == nil {
		return gen.UpdateProjectQualityGate400JSONResponse{BadRequestJSONResponse: httpx.BadRequest("missing body")}, nil
	}
	if req.Body.Rules == nil {
		return gen.UpdateProjectQualityGate400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(missingRules)}, nil
	}
	input := qualityGateInput(*req.Body)
	cmd, err := updatequalitygate.NewCommandByKey(principal.TenantID, string(req.Key), input)
	if apperr.Of(err) == apperr.NotFound {
		return gen.UpdateProjectQualityGate404JSONResponse{NotFoundJSONResponse: httpx.NotFound("project not found")}, nil
	}
	if err != nil {
		return gen.UpdateProjectQualityGate400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
	}
	if _, err := h.deps.UpdateProjectQualityGate.Execute(ctx, cmd); err != nil {
		switch apperr.Of(err) {
		case apperr.NotFound:
			return gen.UpdateProjectQualityGate404JSONResponse{NotFoundJSONResponse: httpx.NotFound("project not found")}, nil
		case apperr.Validation:
			return gen.UpdateProjectQualityGate400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
		case apperr.Conflict:
			return gen.UpdateProjectQualityGate409JSONResponse(httpx.NewProblem(http.StatusConflict, httpx.Reason(err))), nil
		default:
			return nil, fmt.Errorf("update the quality gate of the project: %w", err)
		}
	}
	return gen.UpdateProjectQualityGate204Response{}, nil
}

func (h *Handler) AdoptProjectQualityGate(ctx context.Context, req gen.AdoptProjectQualityGateRequestObject) (gen.AdoptProjectQualityGateResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.AdoptProjectQualityGate401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}
	if req.Body == nil {
		return gen.AdoptProjectQualityGate400JSONResponse{BadRequestJSONResponse: httpx.BadRequest("missing body")}, nil
	}
	if req.Body.Rules == nil {
		return gen.AdoptProjectQualityGate400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(missingInitialRules)}, nil
	}
	input := qualityGateInput(*req.Body)
	cmd, err := adoptinitialgate.NewCommandByKey(principal.TenantID, string(req.Key), input)
	if apperr.Of(err) == apperr.NotFound {
		return gen.AdoptProjectQualityGate404JSONResponse{NotFoundJSONResponse: httpx.NotFound("project not found")}, nil
	}
	if err != nil {
		return gen.AdoptProjectQualityGate400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
	}
	if _, err := h.deps.AdoptProjectQualityGate.Execute(ctx, cmd); err != nil {
		switch apperr.Of(err) {
		case apperr.NotFound:
			return gen.AdoptProjectQualityGate404JSONResponse{NotFoundJSONResponse: httpx.NotFound("project not found")}, nil
		case apperr.Validation:
			return gen.AdoptProjectQualityGate400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
		case apperr.Conflict:
			return gen.AdoptProjectQualityGate409JSONResponse(httpx.NewProblem(http.StatusConflict, httpx.Reason(err))), nil
		default:
			return nil, fmt.Errorf("adopt quality gate: %w", err)
		}
	}
	return gen.AdoptProjectQualityGate201Response{}, nil
}

func (h *Handler) UpdateProjectDefaultBranch(ctx context.Context, req gen.UpdateProjectDefaultBranchRequestObject) (gen.UpdateProjectDefaultBranchResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.UpdateProjectDefaultBranch401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}
	if req.Body == nil {
		return gen.UpdateProjectDefaultBranch400JSONResponse{BadRequestJSONResponse: httpx.BadRequest("missing body")}, nil
	}
	cmd, err := updatedefaultbranch.NewCommandByKey(principal.TenantID, string(req.Key), req.Body.DefaultBranch)
	if apperr.Of(err) == apperr.NotFound {
		return gen.UpdateProjectDefaultBranch404JSONResponse{NotFoundJSONResponse: httpx.NotFound("project not found")}, nil
	}
	if err != nil {
		return gen.UpdateProjectDefaultBranch400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
	}
	if _, err := h.deps.UpdateProjectDefaultBranch.Execute(ctx, cmd); err != nil {
		switch apperr.Of(err) {
		case apperr.NotFound:
			return gen.UpdateProjectDefaultBranch404JSONResponse{NotFoundJSONResponse: httpx.NotFound("project not found")}, nil
		case apperr.Validation:
			return gen.UpdateProjectDefaultBranch400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
		case apperr.Conflict:
			return gen.UpdateProjectDefaultBranch409JSONResponse(httpx.NewProblem(http.StatusConflict, httpx.Reason(err))), nil
		default:
			return nil, fmt.Errorf("update default branch: %w", err)
		}
	}
	return gen.UpdateProjectDefaultBranch204Response{}, nil
}

func (h *Handler) UpdateProjectLanguages(ctx context.Context, req gen.UpdateProjectLanguagesRequestObject) (gen.UpdateProjectLanguagesResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.UpdateProjectLanguages401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}
	if req.Body == nil {
		return gen.UpdateProjectLanguages400JSONResponse{BadRequestJSONResponse: httpx.BadRequest("missing body")}, nil
	}
	if req.Body.Languages == nil {
		return gen.UpdateProjectLanguages400JSONResponse{BadRequestJSONResponse: httpx.BadRequest("languages is required: send [] to clear them")}, nil
	}
	cmd, err := updatelanguages.NewCommandByKey(principal.TenantID, string(req.Key), req.Body.Languages)
	if apperr.Of(err) == apperr.NotFound {
		return gen.UpdateProjectLanguages404JSONResponse{NotFoundJSONResponse: httpx.NotFound("project not found")}, nil
	}
	if err != nil {
		return gen.UpdateProjectLanguages400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
	}
	if _, err := h.deps.UpdateProjectLanguages.Execute(ctx, cmd); err != nil {
		switch apperr.Of(err) {
		case apperr.NotFound:
			return gen.UpdateProjectLanguages404JSONResponse{NotFoundJSONResponse: httpx.NotFound("project not found")}, nil
		case apperr.Validation:
			return gen.UpdateProjectLanguages400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
		case apperr.Conflict:
			return gen.UpdateProjectLanguages409JSONResponse(httpx.NewProblem(http.StatusConflict, httpx.Reason(err))), nil
		default:
			return nil, fmt.Errorf("update the languages of the project: %w", err)
		}
	}
	return gen.UpdateProjectLanguages204Response{}, nil
}

func (h *Handler) fetchProjectDetail(ctx context.Context, tenantID, key string) (*projectgetbykey.ProjectDetail, error) {
	q, err := projectgetbykey.NewQuery(tenantID, key)
	if err != nil {
		return nil, fmt.Errorf("build the query of the project: %w", err)
	}
	detail, err := h.deps.GetProject.Execute(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("get the project %s: %w", key, err)
	}
	return detail, nil
}
