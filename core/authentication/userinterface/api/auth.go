package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/usegavel/gavel/core/authentication/application/changepassword"
	"github.com/usegavel/gavel/core/authentication/application/createuser"
	"github.com/usegavel/gavel/core/authentication/application/issuetoken"
	"github.com/usegavel/gavel/core/authentication/application/listmytokens"
	"github.com/usegavel/gavel/core/authentication/application/listtokens"
	"github.com/usegavel/gavel/core/authentication/application/login"
	"github.com/usegavel/gavel/core/authentication/application/logout"
	"github.com/usegavel/gavel/core/authentication/application/resetpassword"
	"github.com/usegavel/gavel/core/authentication/application/revokealltokens"
	"github.com/usegavel/gavel/core/authentication/application/revoketoken"
	"github.com/usegavel/gavel/core/platform/application/apperr"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
)

type Deps struct {
	Login            *login.Handler
	Logout           *logout.Handler
	ChangePassword   *changepassword.Handler
	IssueToken       *issuetoken.Handler
	RevokeToken      *revoketoken.Handler
	ListMyTokens     *listmytokens.Handler
	CreateUser       *createuser.Handler
	ResetPassword    *resetpassword.Handler
	ListUserTokens   *listtokens.Handler
	RevokeUserTokens *revokealltokens.Handler
	Cookie           auth.SessionCookie
	SessionTTL       time.Duration
	DefaultTenant    string
	Now              func() time.Time
}

type Handler struct {
	deps Deps
}

func New(deps Deps) *Handler {
	if deps.Now == nil {
		deps.Now = time.Now
	}
	return &Handler{deps: deps}
}

func (h *Handler) CreateSession(ctx context.Context, req gen.CreateSessionRequestObject) (gen.CreateSessionResponseObject, error) {
	if req.Body == nil {
		return gen.CreateSession400JSONResponse{BadRequestJSONResponse: httpx.BadRequest("missing body")}, nil
	}

	tenant := h.deps.DefaultTenant
	if req.Body.Tenant != nil && *req.Body.Tenant != "" {
		tenant = *req.Body.Tenant
	}
	now := h.deps.Now()
	cmd, err := login.NewCommand(
		tenant,
		string(req.Body.Email),
		req.Body.Password,
		now,
		h.deps.SessionTTL,
	)
	if err != nil {
		return gen.CreateSession400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
	}

	res, err := h.deps.Login.Execute(ctx, cmd)
	if err != nil {
		if errors.Is(err, login.ErrInvalidCredentials) {
			return gen.CreateSession401JSONResponse{InvalidCredentialsJSONResponse: httpx.InvalidCredentials(login.ErrInvalidCredentials.Error())}, nil
		}
		return nil, fmt.Errorf("log in: %w", err)
	}

	return sessionCreated{
		me:      meFromLogin(res),
		cookie:  h.deps.Cookie,
		token:   res.SessionToken,
		expires: res.SessionExpiresAt,
	}, nil
}

func (h *Handler) DeleteCurrentSession(ctx context.Context, _ gen.DeleteCurrentSessionRequestObject) (gen.DeleteCurrentSessionResponseObject, error) {
	if principal, ok := auth.PrincipalFromContext(ctx); ok && principal.ViaAPIToken {
		return gen.DeleteCurrentSession403JSONResponse(httpx.NewProblem(http.StatusForbidden, "an API token has no session: revoke it with DELETE /me/tokens/{id}")), nil
	}
	token := auth.SessionCookieFromContext(ctx, h.deps.Cookie.Name)
	if token != "" {
		cmd, err := logout.NewCommand(token, h.deps.Now())
		if err == nil {
			_, err = h.deps.Logout.Execute(ctx, cmd)
		}
		if err != nil && !errors.Is(err, logout.ErrSessionNotFound) && !errors.Is(err, logout.ErrAlreadyEnded) {
			return nil, fmt.Errorf("end the session: %w", err)
		}
	}
	return sessionDeleted{cookie: h.deps.Cookie}, nil
}

func (h *Handler) GetMe(ctx context.Context, _ gen.GetMeRequestObject) (gen.GetMeResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.GetMe401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}
	return gen.GetMe200JSONResponse(meFromPrincipal(principal)), nil
}

func (h *Handler) ChangeMyPassword(ctx context.Context, req gen.ChangeMyPasswordRequestObject) (gen.ChangeMyPasswordResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.ChangeMyPassword401JSONResponse{CurrentPasswordIncorrectJSONResponse: httpx.CurrentPasswordIncorrect("unauthenticated")}, nil
	}
	if req.Body == nil {
		return gen.ChangeMyPassword400JSONResponse{BadRequestJSONResponse: httpx.BadRequest("missing body")}, nil
	}

	cmd, err := changepassword.NewCommand(principal.UserID, req.Body.CurrentPassword, req.Body.NewPassword, h.deps.Now())
	if err != nil {
		return gen.ChangeMyPassword400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
	}
	if _, err := h.deps.ChangePassword.Execute(ctx, cmd); err != nil {
		switch {
		case errors.Is(err, changepassword.ErrCurrentPasswordWrong):
			return gen.ChangeMyPassword401JSONResponse{CurrentPasswordIncorrectJSONResponse: httpx.CurrentPasswordIncorrect(changepassword.ErrCurrentPasswordWrong.Error())}, nil
		case apperr.Of(err) == apperr.Validation:
			return gen.ChangeMyPassword400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
		default:
			return nil, fmt.Errorf("change password: %w", err)
		}
	}
	return passwordChanged{cookie: h.deps.Cookie}, nil
}
