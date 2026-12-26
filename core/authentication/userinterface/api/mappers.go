package api

import (
	"github.com/oapi-codegen/runtime/types"

	createuser "github.com/usegavel/gavel/core/authentication/application/createuser"
	issuetoken "github.com/usegavel/gavel/core/authentication/application/issuetoken"
	listmytokens "github.com/usegavel/gavel/core/authentication/application/listmytokens"
	"github.com/usegavel/gavel/core/authentication/application/login"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
)

func meFromLogin(res login.Result) gen.Me {
	return gen.Me{
		Id:                 httpx.ParseUUIDOrZero(res.UserID),
		Email:              types.Email(res.Email),
		DisplayName:        res.DisplayName,
		Role:               gen.MeRole(res.Role),
		Permissions:        permissionsOf(res.Permissions),
		TenantId:           httpx.ParseUUIDOrZero(res.TenantID),
		MustChangePassword: res.MustChangePassword,
	}
}

func meFromPrincipal(principal *auth.Principal) gen.Me {
	return gen.Me{
		Id:                 httpx.ParseUUIDOrZero(principal.UserID),
		Email:              types.Email(principal.Email),
		DisplayName:        principal.DisplayName,
		Role:               gen.MeRole(principal.Role),
		Permissions:        permissionsOf(principal.Permissions),
		TenantId:           httpx.ParseUUIDOrZero(principal.TenantID),
		MustChangePassword: principal.MustChangePassword,
	}
}

func tokenSummaryFromView(token listmytokens.TokenSummary) gen.TokenSummary {
	return gen.TokenSummary{
		Id:         httpx.ParseUUIDOrZero(token.ID),
		Name:       token.Name,
		Prefix:     token.Prefix,
		Scopes:     token.Scopes,
		CreatedAt:  token.CreatedAt,
		LastUsedAt: token.LastUsedAt,
		ExpiresAt:  token.ExpiresAt,
		IsRevoked:  token.IsRevoked,
		IsExpired:  token.IsExpired,
	}
}

func createdTokenFromIssue(res issuetoken.Result) gen.CreateMyToken201JSONResponse {
	return gen.CreateMyToken201JSONResponse{
		Id:     httpx.ParseUUIDOrZero(res.TokenID),
		Name:   res.Name,
		Scopes: res.Scopes,
		Token:  res.PlainSecret,
		Prefix: res.TokenPrefix,
	}
}

func createdUserFromResult(res createuser.Result) gen.CreateUser201JSONResponse {
	return gen.CreateUser201JSONResponse{
		Id:    httpx.ParseUUIDOrZero(res.UserID),
		Email: types.Email(res.Email),
		Role:  gen.CreatedUserRole(res.Role),
	}
}

func permissionsOf(names []string) []gen.MePermissions {
	permissions := make([]gen.MePermissions, 0, len(names))
	for _, name := range names {
		permissions = append(permissions, gen.MePermissions(name))
	}
	return permissions
}
