package getsource

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/shared/application/apperr"
	"github.com/usegavel/gavel/core/supporting/application/filecoverage"
	"github.com/usegavel/gavel/core/supporting/application/filefindings"
	"github.com/usegavel/gavel/core/supporting/application/projectids"
	"github.com/usegavel/gavel/core/supporting/application/sourcefile"
)

type View struct {
	Content     []byte
	ContentType string
	WithContext bool
	Coverage    *filecoverage.Coverage
	Findings    []filefindings.Finding
}

type Handler struct {
	projects projectids.ProjectIDs
	blobs    sourcefile.Blobs
	coverage filecoverage.Fetcher
	findings filefindings.Fetcher
}

func NewHandler(projects projectids.ProjectIDs, blobs sourcefile.Blobs, coverage filecoverage.Fetcher, findings filefindings.Fetcher) *Handler {
	if projects == nil {
		panic("getsource: project ids must not be nil")
	}
	if blobs == nil {
		panic("getsource: blobs must not be nil")
	}
	if coverage == nil {
		panic("getsource: file coverage must not be nil")
	}
	if findings == nil {
		panic("getsource: file findings must not be nil")
	}
	return &Handler{projects: projects, blobs: blobs, coverage: coverage, findings: findings}
}

func (h *Handler) Execute(ctx context.Context, query Query) (View, error) {
	projectID, err := h.projects.IDOf(ctx, query.TenantID(), query.ProjectKey())
	if err != nil {
		if apperr.Of(err) == apperr.NotFound {
			return View{}, fmt.Errorf("%w: %s: %w", sourcefile.ErrProjectNotFound, query.ProjectKey(), err)
		}
		return View{}, fmt.Errorf("id of project %s: %w", query.ProjectKey(), err)
	}
	content, contentType, err := h.blobs.Fetch(ctx, projectID, query.Commit(), query.Path().String())
	if err != nil {
		if apperr.Of(err) == apperr.NotFound {
			return View{}, fmt.Errorf("%w: %s: %w", sourcefile.ErrSourceNotFound, query.Path(), err)
		}
		return View{}, fmt.Errorf("fetch source %s: %w", query.Path(), err)
	}
	if contentType == "" {
		contentType = query.Path().ContentType()
	}
	view := View{Content: content, ContentType: contentType}
	if !query.WithCaseFile() {
		return view, nil
	}
	view.WithContext = true
	view.Coverage, err = h.coverage.Fetch(ctx, query.TenantID(), query.CaseFileID(), query.Path().String())
	if err != nil {
		return View{}, fmt.Errorf("coverage of %s: %w", query.Path(), err)
	}
	view.Findings, err = h.findings.Fetch(ctx, query.TenantID(), query.CaseFileID(), query.Path().String())
	if err != nil {
		return View{}, fmt.Errorf("findings of file: %w", err)
	}
	return view, nil
}
