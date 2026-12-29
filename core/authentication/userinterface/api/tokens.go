package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/usegavel/gavel/core/authentication/application/issuetoken"
	"github.com/usegavel/gavel/core/authentication/application/listmytokens"
	"github.com/usegavel/gavel/core/authentication/application/listtokens"
	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/application/revokealltokens"
	"github.com/usegavel/gavel/core/authentication/application/revoketoken"
	"github.com/usegavel/gavel/core/platform/application/apperr"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
	auth "github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
)

func (h *Handler) ListMyTokens(ctx context.Context, req gen.ListMyTokensRequestObject) (gen.ListMyTokensResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.ListMyTokens401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}

	limit, offset, cursorErr := httpx.PageFromCursor(req.Params.Limit, req.Params.Cursor)
	if cursorErr != nil {
		return gen.ListMyTokens400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(cursorErr))}, nil
	}
	q, err := listmytokens.NewQuery(principal.UserID, h.deps.Now(), limit, offset)
	if err != nil {
		return nil, fmt.Errorf("build the query of my tokens: %w", err)
	}
	res, err := h.deps.ListMyTokens.Execute(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list my tokens: %w", err)
	}

	items := make([]gen.TokenSummary, 0, len(res.Tokens))
	for _, t := range res.Tokens {
		items = append(items, tokenSummaryFromView(t))
	}
	return gen.ListMyTokens200JSONResponse{Items: items, NextCursor: httpx.NextCursor(offset+len(items), res.Total)}, nil
}

func (h *Handler) CreateMyToken(ctx context.Context, req gen.CreateMyTokenRequestObject) (gen.CreateMyTokenResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.CreateMyToken401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}
	if req.Body == nil {
		return gen.CreateMyToken400JSONResponse{BadRequestJSONResponse: httpx.BadRequest("missing body")}, nil
	}

	scopes := make([]string, 0, len(req.Body.Scopes))
	for _, sc := range req.Body.Scopes {
		scopes = append(scopes, string(sc))
	}

	now := h.deps.Now()
	duration := issuetoken.NoDuration()
	if req.Body.ExpiresInDays != nil {
		asked, err := issuetoken.DurationOfDays(*req.Body.ExpiresInDays)
		if err != nil {
			return gen.CreateMyToken400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
		}
		duration = asked
	}

	asker, err := issuetoken.NewAsker(principal.Permissions, principal.APITokenEndsAt)
	if err != nil {
		return nil, fmt.Errorf("what the principal may give: %w", err)
	}
	cmd, err := issuetoken.NewCommand(principal.UserID, req.Body.Name, scopes, now, duration, asker)
	if err != nil {
		return gen.CreateMyToken400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
	}
	res, err := h.deps.IssueToken.Execute(ctx, cmd)
	if err != nil {
		switch apperr.Of(err) {
		case apperr.Validation:
			return gen.CreateMyToken400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
		case apperr.Forbidden:
			_, reason, _ := apperr.ReasonOf(err)
			return gen.CreateMyToken403JSONResponse(httpx.NewProblem(http.StatusForbidden, reason)), nil
		default:
			return nil, fmt.Errorf("issue token: %w", err)
		}
	}
	return createdTokenFromIssue(res), nil
}

func (h *Handler) DeleteMyToken(ctx context.Context, req gen.DeleteMyTokenRequestObject) (gen.DeleteMyTokenResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.DeleteMyToken401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}

	cmd, err := revoketoken.NewCommand(req.Id.String(), principal.UserID, h.deps.Now())
	if err != nil {
		return gen.DeleteMyToken400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
	}
	if _, err := h.deps.RevokeToken.Execute(ctx, cmd); err != nil {
		switch apperr.Of(err) {
		case apperr.Forbidden:
			return gen.DeleteMyToken403JSONResponse(httpx.NewProblem(http.StatusForbidden, "not your token")), nil
		case apperr.NotFound:
			return gen.DeleteMyToken404JSONResponse{NotFoundJSONResponse: httpx.NotFound("token not found")}, nil
		case apperr.Validation:
			return gen.DeleteMyToken400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
		default:
			return nil, fmt.Errorf("revoke token: %w", err)
		}
	}
	return gen.DeleteMyToken204Response{}, nil
}

func (h *Handler) ListUserTokens(ctx context.Context, req gen.ListUserTokensRequestObject) (gen.ListUserTokensResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.ListUserTokens401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}
	limit, offset, cursorErr := httpx.PageFromCursor(req.Params.Limit, req.Params.Cursor)
	if cursorErr != nil {
		return gen.ListUserTokens400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(cursorErr))}, nil
	}
	query, err := listtokens.NewQuery(principal.TenantID, req.Id.String(), h.deps.Now(), limit, offset)
	if err != nil {
		return gen.ListUserTokens400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
	}
	res, err := h.deps.ListUserTokens.Execute(ctx, query)
	if err != nil {
		if errors.Is(err, members.ErrMemberNotFound) {
			return gen.ListUserTokens404JSONResponse{NotFoundJSONResponse: httpx.NotFound("person not found")}, nil
		}
		return nil, fmt.Errorf("list the tokens of a person: %w", err)
	}
	items := make([]gen.TokenSummary, 0, len(res.Tokens))
	for _, t := range res.Tokens {
		items = append(items, tokenSummaryFromView(t))
	}
	return gen.ListUserTokens200JSONResponse{Items: items, NextCursor: httpx.NextCursor(offset+len(items), res.Total)}, nil
}

func (h *Handler) RevokeUserTokens(ctx context.Context, req gen.RevokeUserTokensRequestObject) (gen.RevokeUserTokensResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.RevokeUserTokens401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}
	cmd, err := revokealltokens.NewCommand(principal.TenantID, req.Id.String(), h.deps.Now())
	if err != nil {
		return gen.RevokeUserTokens400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
	}
	res, err := h.deps.RevokeUserTokens.Execute(ctx, cmd)
	if err != nil {
		if errors.Is(err, members.ErrMemberNotFound) {
			return gen.RevokeUserTokens404JSONResponse{NotFoundJSONResponse: httpx.NotFound("person not found")}, nil
		}
		return nil, fmt.Errorf("revoke the tokens of a person: %w", err)
	}
	return gen.RevokeUserTokens200JSONResponse{Revoked: res.Revoked}, nil
}
