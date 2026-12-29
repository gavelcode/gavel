package source

import (
	"context"
	"errors"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/getsource"
	"github.com/usegavel/gavel/core/casefile/application/savesource"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
	auth "github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
)

type Deps struct {
	GetSource  *getsource.Handler
	SaveSource *savesource.Handler
}

type Handler struct {
	deps Deps
}

func New(deps Deps) *Handler {
	if deps.GetSource == nil {
		panic("source: get source handler must not be nil")
	}
	if deps.SaveSource == nil {
		panic("source: save source handler must not be nil")
	}
	return &Handler{deps: deps}
}

func (h *Handler) UploadCaseFileSource(ctx context.Context, req gen.UploadCaseFileSourceRequestObject) (gen.UploadCaseFileSourceResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.UploadCaseFileSource401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}
	if req.Body == nil {
		return gen.UploadCaseFileSource400JSONResponse{BadRequestJSONResponse: httpx.BadRequest("request body is required")}, nil
	}
	files := make([]savesource.File, 0, len(req.Body.Files))
	for _, file := range req.Body.Files {
		files = append(files, savesource.File{Path: file.Path, Content: file.Content})
	}
	cmd, err := savesource.NewCommand(principal.TenantID, req.Id.String(), files)
	if err != nil {
		if errors.Is(err, savesource.ErrInvalidCommand) {
			return gen.UploadCaseFileSource400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
		}
		return nil, fmt.Errorf("upload source command: %w", err)
	}
	if _, err := h.deps.SaveSource.Execute(ctx, cmd); err != nil {
		return nil, fmt.Errorf("upload source: %w", err)
	}
	return gen.UploadCaseFileSource204Response{}, nil
}

func (h *Handler) GetCaseFileSource(ctx context.Context, req gen.GetCaseFileSourceRequestObject) (gen.GetCaseFileSourceResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.GetCaseFileSource401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}
	query, err := getsource.NewQuery(principal.TenantID, req.Id.String(), req.Params.Path)
	if err != nil {
		if errors.Is(err, getsource.ErrInvalidQuery) {
			return gen.GetCaseFileSource400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
		}
		return nil, fmt.Errorf("get source query: %w", err)
	}
	found, err := h.deps.GetSource.Execute(ctx, query)
	switch {
	case err != nil:
		return nil, fmt.Errorf("get source: %w", err)
	}
	return gen.GetCaseFileSource200JSONResponse{Content: found.Content, Coverage: coverageDataOf(found.Coverage)}, nil
}

func coverageDataOf(found *getsource.Coverage) *gen.FileCoverageData {
	if found == nil {
		return nil
	}
	return &gen.FileCoverageData{
		CoveredLines:   toInt32Slice(found.Covered),
		UncoveredLines: toInt32Slice(found.Uncovered),
	}
}

func toInt32Slice(lines []int) []int32 {
	out := make([]int32, len(lines))
	for index, line := range lines {
		out[index] = int32(line)
	}
	return out
}
