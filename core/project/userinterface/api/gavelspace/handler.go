package gavelspace

import (
	"context"
	"fmt"
	"net/http"

	"github.com/usegavel/gavel/core/platform/application/apperr"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
	auth "github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
	gscreate "github.com/usegavel/gavel/core/project/application/gavelspace/create"
	gsdeclare "github.com/usegavel/gavel/core/project/application/gavelspace/declare"
	gsdelete "github.com/usegavel/gavel/core/project/application/gavelspace/deletegavelspace"
	gsget "github.com/usegavel/gavel/core/project/application/gavelspace/get"
	gslist "github.com/usegavel/gavel/core/project/application/gavelspace/list"
	gsregisterproject "github.com/usegavel/gavel/core/project/application/gavelspace/registerproject"
	gsremoveproject "github.com/usegavel/gavel/core/project/application/gavelspace/removeproject"
)

type Deps struct {
	ListGavelspaces           *gslist.Handler
	CreateGavelspace          *gscreate.Handler
	GetGavelspace             *gsget.Handler
	DeleteGavelspace          *gsdelete.Handler
	DeclareGavelspace         *gsdeclare.Handler
	RegisterGavelspaceProject *gsregisterproject.Handler
	RemoveGavelspaceProject   *gsremoveproject.Handler
}

type Handler struct {
	deps Deps
}

func New(deps Deps) *Handler {
	switch {
	case deps.ListGavelspaces == nil:
		panic("gavelspace api: list handler must not be nil")
	case deps.CreateGavelspace == nil:
		panic("gavelspace api: create handler must not be nil")
	case deps.GetGavelspace == nil:
		panic("gavelspace api: get handler must not be nil")
	case deps.DeleteGavelspace == nil:
		panic("gavelspace api: delete handler must not be nil")
	case deps.DeclareGavelspace == nil:
		panic("gavelspace api: declare handler must not be nil")
	case deps.RegisterGavelspaceProject == nil:
		panic("gavelspace api: register project handler must not be nil")
	case deps.RemoveGavelspaceProject == nil:
		panic("gavelspace api: remove project handler must not be nil")
	}
	return &Handler{deps: deps}
}

func (h *Handler) ListGavelspaces(ctx context.Context, req gen.ListGavelspacesRequestObject) (gen.ListGavelspacesResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.ListGavelspaces401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}

	limit, offset, cursorErr := httpx.PageFromCursor(req.Params.Limit, req.Params.Cursor)
	if cursorErr != nil {
		return gen.ListGavelspaces400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(cursorErr))}, nil
	}

	q, err := gslist.NewQuery(principal.TenantID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("build the query of the gavelspaces: %w", err)
	}
	res, err := h.deps.ListGavelspaces.Execute(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list the gavelspaces: %w", err)
	}

	items := make([]gen.Gavelspace, 0, len(res.Items))
	for _, item := range res.Items {
		items = append(items, gavelspaceFromSummary(item))
	}
	return gen.ListGavelspaces200JSONResponse{
		Items:      items,
		NextCursor: httpx.NextCursor(offset+len(items), res.Total),
	}, nil
}

func (h *Handler) CreateGavelspace(ctx context.Context, req gen.CreateGavelspaceRequestObject) (gen.CreateGavelspaceResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.CreateGavelspace401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}
	if req.Body == nil {
		return gen.CreateGavelspace400JSONResponse{BadRequestJSONResponse: httpx.BadRequest("missing body")}, nil
	}

	cmd, err := gscreate.NewCommand(principal.TenantID, req.Body.Name)
	if err != nil {
		return gen.CreateGavelspace400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
	}
	res, err := h.deps.CreateGavelspace.Execute(ctx, cmd)
	if err != nil {
		kind, reason, classified := apperr.ReasonOf(err)
		switch {
		case classified && kind == apperr.Conflict:
			return gen.CreateGavelspace409JSONResponse(httpx.NewProblem(http.StatusConflict, reason)), nil
		case classified && kind == apperr.Validation:
			return gen.CreateGavelspace400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(reason)}, nil
		default:
			return nil, fmt.Errorf("create the gavelspace: %w", err)
		}
	}
	return gen.CreateGavelspace201JSONResponse{Name: res.Name}, nil
}

func (h *Handler) GetGavelspace(ctx context.Context, req gen.GetGavelspaceRequestObject) (gen.GetGavelspaceResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.GetGavelspace401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}

	q, err := gsget.NewQuery(principal.TenantID, req.Name)
	if err != nil {
		return nil, fmt.Errorf("build the query of the gavelspace: %w", err)
	}
	detail, err := h.deps.GetGavelspace.Execute(ctx, q)
	if err != nil {
		if kind, reason, classified := apperr.ReasonOf(err); classified && kind == apperr.NotFound {
			return gen.GetGavelspace404JSONResponse{NotFoundJSONResponse: httpx.NotFound(reason)}, nil
		}
		return nil, fmt.Errorf("get the gavelspace: %w", err)
	}

	projects := make([]gen.GavelspaceProject, 0, len(detail.Projects))
	for _, proj := range detail.Projects {
		projects = append(projects, projectRefFromView(proj))
	}
	return gen.GetGavelspace200JSONResponse{
		Name:      detail.Name,
		Projects:  projects,
		CreatedAt: detail.CreatedAt,
	}, nil
}

func (h *Handler) DeleteGavelspace(ctx context.Context, req gen.DeleteGavelspaceRequestObject) (gen.DeleteGavelspaceResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.DeleteGavelspace401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}

	cmd, err := gsdelete.NewCommand(principal.TenantID, req.Name)
	if err != nil {
		return gen.DeleteGavelspace400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
	}
	if _, err := h.deps.DeleteGavelspace.Execute(ctx, cmd); err != nil {
		if kind, reason, classified := apperr.ReasonOf(err); classified && kind == apperr.NotFound {
			return gen.DeleteGavelspace404JSONResponse{NotFoundJSONResponse: httpx.NotFound(reason)}, nil
		}
		return nil, fmt.Errorf("delete the gavelspace: %w", err)
	}
	return gen.DeleteGavelspace204Response{}, nil
}

func (h *Handler) DeclareGavelspace(ctx context.Context, req gen.DeclareGavelspaceRequestObject) (gen.DeclareGavelspaceResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.DeclareGavelspace401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}
	if req.Body == nil {
		return gen.DeclareGavelspace400JSONResponse{BadRequestJSONResponse: httpx.BadRequest("missing body")}, nil
	}

	cmd, err := gsdeclare.NewCommand(principal.TenantID, req.Name, req.Body.ProjectKeys)
	if err != nil {
		return gen.DeclareGavelspace400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
	}
	res, err := h.deps.DeclareGavelspace.Execute(ctx, cmd)
	if err != nil {
		kind, reason, classified := apperr.ReasonOf(err)
		switch {
		case classified && kind == apperr.NotFound:
			return gen.DeclareGavelspace404JSONResponse(httpx.NewProblem(http.StatusNotFound, reason)), nil
		case classified && kind == apperr.Conflict:
			return gen.DeclareGavelspace409JSONResponse(httpx.NewProblem(http.StatusConflict, adviseOnTaken(err, reason))), nil
		case classified && kind == apperr.Validation:
			return gen.DeclareGavelspace400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(reason)}, nil
		default:
			return nil, fmt.Errorf("declare the gavelspace: %w", err)
		}
	}
	added := res.Added
	if added == nil {
		added = []string{}
	}
	return gen.DeclareGavelspace200JSONResponse{Created: res.Created, Added: added}, nil
}

func (h *Handler) RegisterGavelspaceProject(ctx context.Context, req gen.RegisterGavelspaceProjectRequestObject) (gen.RegisterGavelspaceProjectResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.RegisterGavelspaceProject401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}
	if req.Body == nil {
		return gen.RegisterGavelspaceProject400JSONResponse{BadRequestJSONResponse: httpx.BadRequest("missing body")}, nil
	}

	cmd, err := gsregisterproject.NewCommand(principal.TenantID, req.Name, req.Body.ProjectId.String())
	if err != nil {
		return gen.RegisterGavelspaceProject400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
	}
	if _, err := h.deps.RegisterGavelspaceProject.Execute(ctx, cmd); err != nil {
		kind, reason, classified := apperr.ReasonOf(err)
		switch {
		case classified && kind == apperr.NotFound:
			return gen.RegisterGavelspaceProject404JSONResponse(httpx.NewProblem(http.StatusNotFound, reason)), nil
		case classified && kind == apperr.Validation:
			return gen.RegisterGavelspaceProject400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(reason)}, nil
		case classified && kind == apperr.Conflict:
			return gen.RegisterGavelspaceProject409JSONResponse(httpx.NewProblem(http.StatusConflict, adviseOnTaken(err, reason))), nil
		default:
			return nil, fmt.Errorf("register project in gavelspace %s: %w", req.Name, err)
		}
	}
	return gen.RegisterGavelspaceProject204Response{}, nil
}

func (h *Handler) RemoveGavelspaceProject(ctx context.Context, req gen.RemoveGavelspaceProjectRequestObject) (gen.RemoveGavelspaceProjectResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.RemoveGavelspaceProject401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}

	cmd, err := gsremoveproject.NewCommand(principal.TenantID, req.Name, req.ProjectId.String())
	if err != nil {
		return gen.RemoveGavelspaceProject400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
	}
	if _, err := h.deps.RemoveGavelspaceProject.Execute(ctx, cmd); err != nil {
		kind, reason, classified := apperr.ReasonOf(err)
		switch {
		case classified && kind == apperr.NotFound:
			return gen.RemoveGavelspaceProject404JSONResponse{NotFoundJSONResponse: httpx.NotFound(reason)}, nil
		case classified && kind == apperr.Validation:
			return gen.RemoveGavelspaceProject400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(reason)}, nil
		default:
			return nil, fmt.Errorf("remove project from gavelspace %s: %w", req.Name, err)
		}
	}
	return gen.RemoveGavelspaceProject204Response{}, nil
}
