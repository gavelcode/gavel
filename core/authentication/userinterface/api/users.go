package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/usegavel/gavel/core/authentication/application/createuser"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
	auth "github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
	"github.com/usegavel/gavel/core/shared/application/apperr"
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
	if req.Body.Role != nil && *req.Body.Role != "" {
		role = string(*req.Body.Role)
	}

	cmd, err := createuser.NewCommand(principal.TenantID, string(req.Body.Email), req.Body.DisplayName, role, req.Body.Password, true, h.deps.Now())
	if err != nil {
		return gen.CreateUser400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(err.Error())}, nil
	}
	res, err := h.deps.CreateUser.Execute(ctx, cmd)
	if err != nil {
		switch apperr.Of(err) {
		case apperr.Conflict:
			if errors.Is(err, createuser.ErrMemberWithoutPassword) {
				return gen.CreateUser409JSONResponse(httpx.NewProblem(http.StatusConflict, err.Error())), nil
			}
			return gen.CreateUser409JSONResponse(httpx.NewProblem(http.StatusConflict, "email already exists")), nil
		case apperr.Validation:
			return gen.CreateUser400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(err.Error())}, nil
		default:
			return nil, fmt.Errorf("create user: %w", err)
		}
	}
	return createdUserFromResult(res), nil
}
