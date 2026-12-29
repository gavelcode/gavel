package api

import (
	"context"
	"fmt"
	"strings"

	"github.com/usegavel/gavel/apps/server/internal/search/find"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
)

const DefaultLimit = 10

type Deps struct {
	Search *find.Handler
}

type Handler struct {
	deps Deps
}

func New(deps Deps) *Handler {
	return &Handler{deps: deps}
}

func (h *Handler) Search(ctx context.Context, req gen.SearchRequestObject) (gen.SearchResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.Search401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}
	query := ""
	if req.Params.Q != nil {
		query = *req.Params.Q
	}
	if strings.TrimSpace(query) == "" {
		return gen.Search200JSONResponse{Results: []gen.SearchResult{}}, nil
	}
	limit := httpx.PageLimit(req.Params.Limit, DefaultLimit)
	searchRequest, err := find.NewQuery(principal.TenantID, query, limit)
	if err != nil {
		return nil, fmt.Errorf("build the search query: %w", err)
	}
	res, err := h.deps.Search.Execute(ctx, searchRequest)
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}
	items := make([]gen.SearchResult, 0, len(res.Items))
	for _, sr := range res.Items {
		items = append(items, resultFromQuery(sr))
	}
	return gen.Search200JSONResponse{Results: items}, nil
}
