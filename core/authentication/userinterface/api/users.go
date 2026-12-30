package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/usegavel/gavel/core/authentication/application/createuser"
	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/application/resetpassword"
	"github.com/usegavel/gavel/core/platform/application/apperr"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
	auth "github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
)

func (h *Handler) CreateUser(ctx context.Context, req gen.CreateUserRequestObject) (gen.CreateUserResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.CreateUser401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}
	if req.Body == nil {
		return gen.CreateUser400JSONResponse{BadRequestJSONResponse: httpx.BadRequest("missing body")}, nil
	}

	role := createuser.DefaultRole
	if req.Body.Role != nil {
		role = string(*req.Body.Role)
	}

	cmd, err := createuser.NewCommand(principal.TenantID, string(req.Body.Email), req.Body.DisplayName, role, req.Body.Password, principal.Permissions, h.deps.Now())
	if err != nil {
		return gen.CreateUser400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
	}
	res, err := h.deps.CreateUser.Execute(ctx, cmd)
	if err != nil {
		switch apperr.Of(err) {
		case apperr.Forbidden:
			return gen.CreateUser403JSONResponse{ForbiddenJSONResponse: httpx.Forbidden(httpx.Reason(err))}, nil
		case apperr.Conflict:
			if errors.Is(err, members.ErrEmailTaken) {
				return gen.CreateUser409JSONResponse(httpx.NewProblem(http.StatusConflict, members.ErrEmailTaken.Error())), nil
			}
			return gen.CreateUser409JSONResponse(httpx.NewProblem(http.StatusConflict, httpx.Reason(err))), nil
		case apperr.Validation:
			return gen.CreateUser400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
		default:
			return nil, fmt.Errorf("create user: %w", err)
		}
	}
	return createdUserFromResult(res), nil
}

func (h *Handler) SetUserPassword(ctx context.Context, req gen.SetUserPasswordRequestObject) (gen.SetUserPasswordResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.SetUserPassword401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}
	if req.Body == nil {
		return gen.SetUserPassword400JSONResponse{BadRequestJSONResponse: httpx.BadRequest("missing body")}, nil
	}
	cmd, err := resetpassword.NewCommand(principal.TenantID, req.Id.String(), principal.UserID, req.Body.Password, principal.Permissions, h.deps.Now())
	if err != nil {
		return gen.SetUserPassword400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
	}
	if _, err := h.deps.ResetPassword.Execute(ctx, cmd); err != nil {
		switch {
		case errors.Is(err, resetpassword.ErrOwnPassword):
			return gen.SetUserPassword409JSONResponse(httpx.NewProblem(http.StatusConflict, resetpassword.ErrOwnPassword.Error())), nil
		case errors.Is(err, members.ErrMemberNotFound):
			return gen.SetUserPassword404JSONResponse{NotFoundJSONResponse: httpx.NotFound(members.ErrMemberNotFound.Error())}, nil
		case apperr.Of(err) == apperr.Forbidden:
			return gen.SetUserPassword403JSONResponse{ForbiddenJSONResponse: httpx.Forbidden(httpx.Reason(err))}, nil
		case apperr.Of(err) == apperr.Validation:
			return gen.SetUserPassword400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
		default:
			return nil, fmt.Errorf("give a temporary password: %w", err)
		}
	}
	return gen.SetUserPassword204Response{}, nil
}
