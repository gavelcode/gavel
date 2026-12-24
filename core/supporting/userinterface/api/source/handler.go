package source

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
	auth "github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
	"github.com/usegavel/gavel/core/supporting/application/filefindings"
	"github.com/usegavel/gavel/core/supporting/application/getsource"
	"github.com/usegavel/gavel/core/supporting/application/savesource"
	"github.com/usegavel/gavel/core/supporting/application/sourcefile"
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

func (h *Handler) UploadProjectSource(ctx context.Context, req gen.UploadProjectSourceRequestObject) (gen.UploadProjectSourceResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.UploadProjectSource401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}
	if req.Body == nil {
		return gen.UploadProjectSource400JSONResponse{BadRequestJSONResponse: httpx.BadRequest("request body is required")}, nil
	}
	files := make([]savesource.File, 0, len(req.Body.Files))
	for _, file := range req.Body.Files {
		files = append(files, savesource.File{Path: file.Path, Content: file.Content})
	}
	cmd, err := savesource.NewCommand(principal.TenantID, string(req.Key), req.Body.Commit, files)
	if err != nil {
		if errors.Is(err, savesource.ErrCommitRequired) {
			return gen.UploadProjectSource400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(savesource.ErrCommitRequired.Error())}, nil
		}
		return nil, fmt.Errorf("upload source command: %w", err)
	}
	if err := h.deps.SaveSource.Execute(ctx, cmd); err != nil {
		if errors.Is(err, sourcefile.ErrProjectNotFound) {
			return gen.UploadProjectSource404JSONResponse{NotFoundJSONResponse: httpx.NotFound(sourcefile.ErrProjectNotFound.Error())}, nil
		}
		return nil, fmt.Errorf("upload source: %w", err)
	}
	return gen.UploadProjectSource204Response{}, nil
}

func (h *Handler) GetProjectSource(ctx context.Context, req gen.GetProjectSourceRequestObject) (gen.GetProjectSourceResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.GetProjectSource401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}
	caseFileID := ""
	if req.Params.Casefile != nil {
		caseFileID = req.Params.Casefile.String()
	}
	query, err := getsource.NewQuery(principal.TenantID, string(req.Key), req.Params.Commit, req.Params.Path, caseFileID)
	if err != nil {
		switch {
		case errors.Is(err, getsource.ErrCommitAndPathRequired):
			return gen.GetProjectSource400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(getsource.ErrCommitAndPathRequired.Error())}, nil
		case errors.Is(err, sourcefile.ErrUnsafePath):
			return gen.GetProjectSource400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(sourcefile.ErrUnsafePath.Error())}, nil
		}
		return nil, fmt.Errorf("get source query: %w", err)
	}
	view, err := h.deps.GetSource.Execute(ctx, query)
	if err != nil {
		switch {
		case errors.Is(err, sourcefile.ErrProjectNotFound):
			return gen.GetProjectSource404JSONResponse{NotFoundJSONResponse: httpx.NotFound(sourcefile.ErrProjectNotFound.Error())}, nil
		case errors.Is(err, sourcefile.ErrSourceNotFound):
			return gen.GetProjectSource404JSONResponse{NotFoundJSONResponse: httpx.NotFound(sourcefile.ErrSourceNotFound.Error())}, nil
		}
		return nil, fmt.Errorf("get source: %w", err)
	}
	if view.WithContext {
		return sourceWithContext(view), nil
	}
	return gen.GetProjectSource200AsteriskResponse{
		Body:          io.NopCloser(bytes.NewReader(view.Content)),
		ContentType:   view.ContentType,
		ContentLength: int64(len(view.Content)),
	}, nil
}

func sourceWithContext(view getsource.View) gen.GetProjectSource200JSONResponse {
	resp := gen.GetProjectSource200JSONResponse{Content: string(view.Content)}
	if view.Coverage != nil {
		resp.Coverage = &gen.FileCoverageData{
			CoveredLines:   toInt32Slice(view.Coverage.Covered),
			UncoveredLines: toInt32Slice(view.Coverage.Uncovered),
		}
	}
	if len(view.Findings) > 0 {
		findings := make([]gen.Finding, 0, len(view.Findings))
		for _, violation := range view.Findings {
			findings = append(findings, findingViewToGen(violation))
		}
		resp.Findings = &findings
	}
	return resp
}

func findingViewToGen(violation filefindings.Finding) gen.Finding {
	return gen.Finding{
		Tool:        violation.Tool,
		RuleId:      violation.RuleID,
		Severity:    violation.Severity,
		FilePath:    violation.FilePath,
		Line:        int32(violation.Line),
		Message:     violation.Message,
		Fingerprint: violation.FingerprintID,
		Status:      violation.Status,
		Source:      violation.Source,
		CommitSha:   violation.CommitSHA,
		ProjectKey:  violation.ProjectKey,
		CasefileId:  httpx.ParseUUIDOrZero(violation.CaseFileID),
	}
}

func toInt32Slice(ints []int) []int32 {
	out := make([]int32, len(ints))
	for i, violation := range ints {
		out[i] = int32(violation)
	}
	return out
}
