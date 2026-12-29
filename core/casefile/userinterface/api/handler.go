package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/findingshistory"
	casefileget "github.com/usegavel/gavel/core/casefile/application/get"
	"github.com/usegavel/gavel/core/casefile/application/getbaseline"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	casefilelist "github.com/usegavel/gavel/core/casefile/application/list"
	findinglist "github.com/usegavel/gavel/core/casefile/application/listfindings"
	"github.com/usegavel/gavel/core/platform/application/apperr"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
	auth "github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
)

type Deps struct {
	ListCaseFiles    *casefilelist.Handler
	GetCaseFile      *casefileget.Handler
	ListFindings     *findinglist.Handler
	FindingsHistory  *findingshistory.Handler
	GetBaseline      *getbaseline.Handler
	CreateCaseFile   *createcasefile.Handler
	IngestEvidence   *ingestevidence.Handler
	FinalizeCaseFile *finalize.Handler
	Logger           *slog.Logger
	Now              func() time.Time
}

type Handler struct {
	deps Deps
}

func New(deps Deps) *Handler {
	if deps.Now == nil {
		deps.Now = time.Now
	}
	if deps.Logger == nil {
		deps.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return &Handler{deps: deps}
}

func (h *Handler) ListCaseFiles(ctx context.Context, req gen.ListCaseFilesRequestObject) (gen.ListCaseFilesResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.ListCaseFiles401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}
	limit, offset, cursorErr := httpx.PageFromCursor(req.Params.Limit, req.Params.Cursor)
	if cursorErr != nil {
		return gen.ListCaseFiles400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(cursorErr))}, nil
	}
	projectID := ""
	if req.Params.ProjectId != nil {
		projectID = req.Params.ProjectId.String()
	}
	gavelspace := ""
	if req.Params.Gavelspace != nil {
		gavelspace = *req.Params.Gavelspace
	}
	if projectID == "" && gavelspace == "" {
		return gen.ListCaseFiles400JSONResponse{BadRequestJSONResponse: httpx.BadRequest("project_id or gavelspace is required")}, nil
	}
	q, err := casefilelist.NewQuery(principal.TenantID, casefilelist.Criteria{ProjectID: projectID, Gavelspace: gavelspace, Branch: httpx.Deref(req.Params.Branch), OnlyState: req.Params.OnlyState != nil && *req.Params.OnlyState}, limit, offset)
	if err != nil {
		return gen.ListCaseFiles400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
	}
	res, err := h.deps.ListCaseFiles.Execute(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list the case files: %w", err)
	}
	items := make([]gen.CaseFile, 0, len(res.Items))
	for _, c := range res.Items {
		items = append(items, caseFileFromSummary(c))
	}
	return gen.ListCaseFiles200JSONResponse{Items: items, NextCursor: httpx.NextCursor(offset+len(items), res.Total)}, nil
}

func (h *Handler) GetCaseFile(ctx context.Context, req gen.GetCaseFileRequestObject) (gen.GetCaseFileResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.GetCaseFile401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}
	q, err := casefileget.NewQuery(principal.TenantID, req.Id.String())
	if err != nil {
		return nil, fmt.Errorf("ask for case file %s: %w", req.Id, err)
	}
	detail, err := h.deps.GetCaseFile.Execute(ctx, q)
	if err != nil {
		if apperr.Of(err) == apperr.NotFound {
			return gen.GetCaseFile404JSONResponse{NotFoundJSONResponse: httpx.NotFound("case file not found")}, nil
		}
		return nil, fmt.Errorf("get case file %s: %w", req.Id, err)
	}
	return gen.GetCaseFile200JSONResponse(caseFileDetailFrom(detail)), nil
}

func textOf[T ~string](value *T) string {
	if value == nil {
		return ""
	}
	return string(*value)
}

func (h *Handler) ListFindings(ctx context.Context, req gen.ListFindingsRequestObject) (gen.ListFindingsResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.ListFindings401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}
	limit, offset, cursorErr := httpx.PageFromCursor(req.Params.Limit, req.Params.Cursor)
	if cursorErr != nil {
		return gen.ListFindings400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(cursorErr))}, nil
	}

	criteria := findinglist.Criteria{
		Tool:        httpx.Deref(req.Params.Tool),
		Severity:    textOf(req.Params.Severity),
		Status:      textOf(req.Params.Status),
		FilePath:    httpx.Deref(req.Params.FilePath),
		Fingerprint: httpx.Deref(req.Params.Fingerprint),
		Gavelspace:  httpx.Deref(req.Params.Gavelspace),
	}
	if req.Params.ProjectId != nil {
		criteria.ProjectID = req.Params.ProjectId.String()
	}
	if req.Params.CasefileId != nil {
		criteria.CaseFileID = req.Params.CasefileId.String()
	}

	query, err := findinglist.NewQuery(principal.TenantID, criteria, limit, offset)
	if errors.Is(err, findinglist.ErrInvalidQuery) {
		return gen.ListFindings400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("ask for the findings: %w", err)
	}
	res, err := h.deps.ListFindings.Execute(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list the findings: %w", err)
	}
	items := make([]gen.Finding, 0, len(res.Items))
	for _, f := range res.Items {
		items = append(items, findingFromView(f))
	}
	return gen.ListFindings200JSONResponse{Items: items, NextCursor: httpx.NextCursor(offset+len(items), res.Total)}, nil
}

func (h *Handler) ListProjectCaseFiles(ctx context.Context, req gen.ListProjectCaseFilesRequestObject) (gen.ListProjectCaseFilesResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.ListProjectCaseFiles401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}
	limit, offset, cursorErr := httpx.PageFromCursor(req.Params.Limit, req.Params.Cursor)
	if cursorErr != nil {
		return gen.ListProjectCaseFiles400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(cursorErr))}, nil
	}
	query, err := casefilelist.NewQuery(principal.TenantID, casefilelist.Criteria{ProjectKey: string(req.Key), Branch: httpx.Deref(req.Params.Branch), OnlyState: req.Params.OnlyState != nil && *req.Params.OnlyState}, limit, offset)
	if apperr.Of(err) == apperr.NotFound {
		return gen.ListProjectCaseFiles404JSONResponse{NotFoundJSONResponse: httpx.NotFound("project not found")}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("ask for the case files of project %s: %w", req.Key, err)
	}
	res, err := h.deps.ListCaseFiles.Execute(ctx, query)
	if err != nil {
		if apperr.Of(err) == apperr.NotFound {
			return gen.ListProjectCaseFiles404JSONResponse{NotFoundJSONResponse: httpx.NotFound("project not found")}, nil
		}
		return nil, fmt.Errorf("list the case files of project %s: %w", req.Key, err)
	}
	items := make([]gen.CaseFile, 0, len(res.Items))
	for _, c := range res.Items {
		items = append(items, caseFileFromSummary(c))
	}
	return gen.ListProjectCaseFiles200JSONResponse{Items: items, NextCursor: httpx.NextCursor(offset+len(items), res.Total)}, nil
}

func (h *Handler) GetProjectBaseline(ctx context.Context, req gen.GetProjectBaselineRequestObject) (gen.GetProjectBaselineResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.GetProjectBaseline401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}
	var opts []getbaseline.Option
	if req.Params.Gavelspace != nil {
		opts = append(opts, getbaseline.WithGavelspace(*req.Params.Gavelspace))
	}
	query, err := getbaseline.NewQueryByKey(principal.TenantID, string(req.Key), httpx.Deref(req.Params.Branch), opts...)
	if apperr.Of(err) == apperr.NotFound {
		return gen.GetProjectBaseline404JSONResponse{NotFoundJSONResponse: httpx.NotFound("project not found")}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the baseline of the project: %w", err)
	}
	res, err := h.deps.GetBaseline.Execute(ctx, query)
	if err != nil {
		if apperr.Of(err) == apperr.NotFound {
			return gen.GetProjectBaseline404JSONResponse{NotFoundJSONResponse: httpx.NotFound("project not found")}, nil
		}
		if reason, conflict := conflictOf(err); conflict {
			return gen.GetProjectBaseline409JSONResponse(httpx.NewProblem(http.StatusConflict, reason)), nil
		}
		return nil, fmt.Errorf("get the baseline of the project: %w", err)
	}
	return gen.GetProjectBaseline200JSONResponse{
		Branch:                optionalText(res.Branch),
		Fingerprints:          res.Fingerprints,
		FingerprintsBySubtype: &res.FingerprintsBySubtype,
		ArchitectureIds:       res.ArchIDs,
		ArchitectureKnown:     &res.ArchKnown,
		CoveragePercent:       res.CoveragePercent,
		CoverageScope:         coverageScopeOf(res.CoverageScope),
		CoverageHasFiles:      &res.CoverageHasFiles,
		HasPrevious:           res.HasPrevious,
		FindingOrigins:        findingOriginsOf(res.FindingOrigins),
		ViolationOrigins:      violationOriginsOf(res.ViolationOrigins),
	}, nil
}

func (h *Handler) GetFindingsHistory(ctx context.Context, req gen.GetFindingsHistoryRequestObject) (gen.GetFindingsHistoryResponseObject, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return gen.GetFindingsHistory401JSONResponse{UnauthorizedJSONResponse: httpx.Unauthorized("unauthenticated")}, nil
	}
	days := findingshistory.DefaultDays
	if req.Params.Days != nil {
		days = *req.Params.Days
	}
	query, err := findingshistory.NewQuery(principal.TenantID, req.Params.Gavelspace, days)
	if errors.Is(err, findingshistory.ErrInvalidQuery) {
		return gen.GetFindingsHistory400JSONResponse{BadRequestJSONResponse: httpx.BadRequest(httpx.Reason(err))}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("findings history query: %w", err)
	}
	res, err := h.deps.FindingsHistory.Execute(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("findings history of gavelspace %s: %w", req.Params.Gavelspace, err)
	}
	items := make([]gen.FindingsDay, 0, len(res.Items))
	for _, day := range res.Items {
		items = append(items, gen.FindingsDay{Day: openapi_types.Date{Time: day.Date}, TotalFindings: day.TotalFindings, FormerBranches: formerBranchesOf(day.FormerBranches)})
	}
	return gen.GetFindingsHistory200JSONResponse{Items: items}, nil
}

func conflictOf(err error) (string, bool) {
	kind, reason, classified := apperr.ReasonOf(err)
	return reason, classified && kind == apperr.Conflict
}

func optionalText(text string) *string {
	if text == "" {
		return nil
	}
	return &text
}

func coverageScopeOf(scope *getbaseline.CoverageScope) *struct {
	Excludes *[]string `json:"excludes,omitempty"`
	Pattern  string    `json:"pattern"`
} {
	if scope == nil {
		return nil
	}
	excludes := append([]string{}, scope.Excludes...)
	return &struct {
		Excludes *[]string `json:"excludes,omitempty"`
		Pattern  string    `json:"pattern"`
	}{Excludes: &excludes, Pattern: scope.Pattern}
}
