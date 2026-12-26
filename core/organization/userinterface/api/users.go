package api

import (
	"context"
	"fmt"
	"net/http"

	"github.com/usegavel/gavel/core/organization/application/changerole"
	"github.com/usegavel/gavel/core/organization/application/deactivateuser"
	"github.com/usegavel/gavel/core/organization/application/listmembers"
	"github.com/usegavel/gavel/core/organization/application/reactivateuser"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
	auth "github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
	"github.com/usegavel/gavel/core/shared/application/apperr"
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
	limit, offset := httpx.PageFromCursor(req.Params.Limit, req.Params.Cursor)
	query, err := listmembers.NewQuery(principal.TenantID, text, limit, offset)
	if err != nil {
		return gen.ListUsers400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(err.Error())}, nil
	}
	found, err := h.deps.ListMembers.Execute(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list the people of the organization: %w", err)
	}
	items := make([]gen.UserSummary, 0, len(found.Members))
	for _, member := range found.Members {
		items = append(items, userSummaryOf(member.UserID, member.Email, member.DisplayName, member.Role, member.IsActive, member.CreatedAt))
	}
	return gen.ListUsers200JSONResponse{Items: items, NextCursor: httpx.NextCursor(offset+len(items), found.Total), Total: found.Total}, nil
}

func (h *Handler) UpdateUser(ctx context.Context, req gen.UpdateUserRequestObject) (gen.UpdateUserResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.UpdateUser401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}
	if req.Body == nil || (req.Body.Role == nil && req.Body.IsActive == nil) {
		return gen.UpdateUser400JSONResponse{BadRequestJSONResponse: httpx.BadRequest("send a role, is_active or both")}, nil
	}
	now := h.deps.Now()
	userID := req.Id.String()

	var role *changerole.Command
	if req.Body.Role != nil {
		command, err := changerole.NewCommand(principal.TenantID, userID, string(*req.Body.Role), now)
		if err != nil {
			return gen.UpdateUser400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(err.Error())}, nil
		}
		role = &command
	}
	var deactivate *deactivateuser.Command
	var reactivate *reactivateuser.Command
	if req.Body.IsActive != nil && !*req.Body.IsActive {
		command, err := deactivateuser.NewCommand(principal.TenantID, userID, now)
		if err != nil {
			return gen.UpdateUser400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(err.Error())}, nil
		}
		deactivate = &command
	}
	if req.Body.IsActive != nil && *req.Body.IsActive {
		command, err := reactivateuser.NewCommand(principal.TenantID, userID, now)
		if err != nil {
			return gen.UpdateUser400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(err.Error())}, nil
		}
		reactivate = &command
	}

	var summary gen.UserSummary
	if role != nil {
		changed, err := h.deps.ChangeRole.Execute(ctx, *role)
		if err != nil {
			return h.refused(err)
		}
		summary = userSummaryOf(changed.UserID, changed.Email, changed.DisplayName, changed.Role, changed.IsActive, changed.CreatedAt)
	}
	if deactivate != nil {
		changed, err := h.deps.Deactivate.Execute(ctx, *deactivate)
		if err != nil {
			return h.refused(err)
		}
		summary = userSummaryOf(changed.UserID, changed.Email, changed.DisplayName, changed.Role, changed.IsActive, changed.CreatedAt)
	}
	if reactivate != nil {
		changed, err := h.deps.Reactivate.Execute(ctx, *reactivate)
		if err != nil {
			return h.refused(err)
		}
		summary = userSummaryOf(changed.UserID, changed.Email, changed.DisplayName, changed.Role, changed.IsActive, changed.CreatedAt)
	}
	return gen.UpdateUser200JSONResponse(summary), nil
}

func (h *Handler) refused(err error) (gen.UpdateUserResponseObject, error) {
	kind, reason, classified := apperr.ReasonOf(err)
	if !classified {
		return nil, fmt.Errorf("change a person of the organization: %w", err)
	}
	switch kind {
	case apperr.NotFound:
		return gen.UpdateUser404JSONResponse{NotFoundJSONResponse: httpx.NotFound("person not found")}, nil
	case apperr.Conflict:
		return gen.UpdateUser409JSONResponse(httpx.NewProblem(http.StatusConflict, reason)), nil
	case apperr.Validation:
		return gen.UpdateUser400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(reason)}, nil
	case apperr.Internal, apperr.Forbidden:
		return nil, fmt.Errorf("change a person of the organization: %w", err)
	}
	return nil, fmt.Errorf("change a person of the organization: %w", err)
}
