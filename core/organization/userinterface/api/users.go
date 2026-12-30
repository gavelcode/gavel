package api

import (
	"context"
	"fmt"
	"net/http"

	"github.com/usegavel/gavel/core/organization/application/changemember"
	"github.com/usegavel/gavel/core/organization/application/listmembers"
	"github.com/usegavel/gavel/core/platform/application/apperr"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
	auth "github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
)

func (h *Handler) ListUsers(ctx context.Context, req gen.ListUsersRequestObject) (gen.ListUsersResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.ListUsers401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}
	text := ""
	if req.Params.Q != nil {
		text = *req.Params.Q
	}
	limit, offset, cursorErr := httpx.PageFromCursor(req.Params.Limit, req.Params.Cursor)
	if cursorErr != nil {
		return gen.ListUsers400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(cursorErr))}, nil
	}
	query, err := listmembers.NewQuery(principal.TenantID, text, limit, offset)
	if err != nil {
		return gen.ListUsers400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
	}
	found, err := h.deps.ListMembers.Execute(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list the people of the organization: %w", err)
	}
	items := make([]gen.UserSummary, 0, len(found.Members))
	for _, member := range found.Members {
		items = append(items, userSummaryOf(member.UserID, member.Email, member.DisplayName, member.Role, member.IsActive, member.Pending, member.CreatedAt))
	}
	return gen.ListUsers200JSONResponse{Items: items, NextCursor: httpx.NextCursor(offset+len(items), found.Total), Total: found.Total}, nil
}

func (h *Handler) UpdateUser(ctx context.Context, req gen.UpdateUserRequestObject) (gen.UpdateUserResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.UpdateUser401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}
	if req.Body == nil {
		return gen.UpdateUser400JSONResponse{BadRequestJSONResponse: httpx.BadRequest("send a body")}, nil
	}
	var role *string
	if req.Body.Role != nil {
		asked := string(*req.Body.Role)
		role = &asked
	}
	command, err := changemember.NewCommand(principal.TenantID, req.Id.String(), role, req.Body.IsActive, principal.Permissions, h.deps.Now())
	if err != nil {
		return gen.UpdateUser400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
	}
	changed, err := h.deps.ChangeMember.Execute(ctx, command)
	if err != nil {
		return h.refused(err)
	}
	return gen.UpdateUser200JSONResponse(userSummaryOf(changed.UserID, changed.Email, changed.DisplayName, changed.Role, changed.IsActive, changed.Pending, changed.CreatedAt)), nil
}

func (h *Handler) refused(err error) (gen.UpdateUserResponseObject, error) {
	kind, reason, classified := apperr.ReasonOf(err)
	if !classified {
		return nil, fmt.Errorf("change a person of the organization: %w", err)
	}
	switch kind {
	case apperr.NotFound:
		return gen.UpdateUser404JSONResponse{NotFoundJSONResponse: httpx.NotFound(reason)}, nil
	case apperr.Conflict:
		return gen.UpdateUser409JSONResponse(httpx.NewProblem(http.StatusConflict, reason)), nil
	case apperr.Validation:
		return gen.UpdateUser400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(reason)}, nil
	case apperr.Forbidden:
		return gen.UpdateUser403JSONResponse{ForbiddenJSONResponse: httpx.Forbidden(reason)}, nil
	case apperr.Internal:
		return nil, fmt.Errorf("change a person of the organization: %w", err)
	}
	return nil, fmt.Errorf("change a person of the organization: %w", err)
}
