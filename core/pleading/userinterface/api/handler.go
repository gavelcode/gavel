package api

import (
	"context"
	"fmt"
	"net/http"

	"github.com/usegavel/gavel/core/platform/application/apperr"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
	auth "github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
	pleadingfile "github.com/usegavel/gavel/core/pleading/application/file"
	pleadingget "github.com/usegavel/gavel/core/pleading/application/get"
	pleadinglist "github.com/usegavel/gavel/core/pleading/application/list"
)

type Deps struct {
	ListPleadings *pleadinglist.Handler
	GetPleading   *pleadingget.Handler
	FilePleading  *pleadingfile.Handler
}

type Handler struct {
	deps Deps
}

func New(deps Deps) *Handler {
	return &Handler{deps: deps}
}

func (h *Handler) ListPleadings(ctx context.Context, req gen.ListPleadingsRequestObject) (gen.ListPleadingsResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.ListPleadings401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}
	limit, offset, cursorErr := httpx.PageFromCursor(req.Params.Limit, req.Params.Cursor)
	if cursorErr != nil {
		return gen.ListPleadings400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(cursorErr))}, nil
	}
	projectID := ""
	if req.Params.ProjectId != nil {
		projectID = req.Params.ProjectId.String()
	}
	gavelspace := ""
	if req.Params.Gavelspace != nil {
		gavelspace = *req.Params.Gavelspace
	}
	q, err := pleadinglist.NewQuery(principal.TenantID, projectID, gavelspace, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("build the query of the pleadings: %w", err)
	}
	res, err := h.deps.ListPleadings.Execute(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list the pleadings: %w", err)
	}
	items := make([]gen.Pleading, 0, len(res.Items))
	for _, p := range res.Items {
		items = append(items, pleadingFromSummary(p))
	}
	return gen.ListPleadings200JSONResponse{Items: items, NextCursor: httpx.NextCursor(offset+len(items), res.Total)}, nil
}

func (h *Handler) GetPleading(ctx context.Context, req gen.GetPleadingRequestObject) (gen.GetPleadingResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.GetPleading401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}
	q, err := pleadingget.NewQuery(principal.TenantID, req.Id.String())
	if err != nil {
		return nil, fmt.Errorf("build the query of the pleading: %w", err)
	}
	detail, err := h.deps.GetPleading.Execute(ctx, q)
	if err != nil {
		if apperr.Of(err) == apperr.NotFound {
			return gen.GetPleading404JSONResponse{NotFoundJSONResponse: httpx.NotFound("pleading not found")}, nil
		}
		return nil, fmt.Errorf("get the pleading: %w", err)
	}
	return gen.GetPleading200JSONResponse(pleadingFromDetail(detail)), nil
}

func (h *Handler) ListProjectPleadings(ctx context.Context, req gen.ListProjectPleadingsRequestObject) (gen.ListProjectPleadingsResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.ListProjectPleadings401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}
	limit, offset, cursorErr := httpx.PageFromCursor(req.Params.Limit, req.Params.Cursor)
	if cursorErr != nil {
		return gen.ListProjectPleadings400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(cursorErr))}, nil
	}
	query, err := pleadinglist.NewQueryByKey(principal.TenantID, string(req.Key), limit, offset)
	if apperr.Of(err) == apperr.NotFound {
		return gen.ListProjectPleadings404JSONResponse{NotFoundJSONResponse: httpx.NotFound("project not found")}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("build the query of the pleadings of the project: %w", err)
	}
	res, err := h.deps.ListPleadings.Execute(ctx, query)
	if err != nil {
		if apperr.Of(err) == apperr.NotFound {
			return gen.ListProjectPleadings404JSONResponse{NotFoundJSONResponse: httpx.NotFound("project not found")}, nil
		}
		return nil, fmt.Errorf("list the pleadings of the project: %w", err)
	}
	items := make([]gen.Pleading, 0, len(res.Items))
	for _, p := range res.Items {
		items = append(items, pleadingFromSummary(p))
	}
	return gen.ListProjectPleadings200JSONResponse{Items: items, NextCursor: httpx.NextCursor(offset+len(items), res.Total)}, nil
}

func (h *Handler) FileProjectPleading(ctx context.Context, req gen.FileProjectPleadingRequestObject) (gen.FileProjectPleadingResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.FileProjectPleading401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}
	if req.Body == nil {
		return gen.FileProjectPleading400JSONResponse{BadRequestJSONResponse: httpx.BadRequest("missing body")}, nil
	}
	cmd, err := pleadingfile.NewCommandByKey(
		principal.TenantID,
		string(req.Key),
		int(req.Body.Number),
		req.Body.Title,
		req.Body.Petitioner,
		req.Body.SourceBranch,
		req.Body.TargetBranch,
		req.Body.CommitSha,
		req.Body.RunBranch,
	)
	if apperr.Of(err) == apperr.NotFound {
		return gen.FileProjectPleading404JSONResponse{NotFoundJSONResponse: httpx.NotFound("project not found")}, nil
	}
	if err != nil {
		return gen.FileProjectPleading400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
	}
	res, err := h.deps.FilePleading.Execute(ctx, cmd)
	if err != nil {
		switch apperr.Of(err) {
		case apperr.NotFound:
			return gen.FileProjectPleading404JSONResponse{NotFoundJSONResponse: httpx.NotFound("project not found")}, nil
		case apperr.Conflict:
			return gen.FileProjectPleading409JSONResponse(httpx.NewProblem(http.StatusConflict, httpx.Reason(err))), nil
		case apperr.Validation:
			return gen.FileProjectPleading400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
		default:
			return nil, fmt.Errorf("file the pleading: %w", err)
		}
	}
	filed := gen.FiledPleading{PleadingId: httpx.ParseUUIDOrZero(res.PleadingID)}
	if res.Created {
		return gen.FileProjectPleading201JSONResponse(filed), nil
	}
	return gen.FileProjectPleading200JSONResponse(filed), nil
}
