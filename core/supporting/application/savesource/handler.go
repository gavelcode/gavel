package savesource

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/shared/application/apperr"
	"github.com/usegavel/gavel/core/supporting/application/projectids"
	"github.com/usegavel/gavel/core/supporting/application/sourcefile"
)

type Handler struct {
	projects projectids.ProjectIDs
	blobs    sourcefile.Blobs
}

func NewHandler(projects projectids.ProjectIDs, blobs sourcefile.Blobs) *Handler {
	if projects == nil {
		panic("savesource: project ids must not be nil")
	}
	if blobs == nil {
		panic("savesource: blobs must not be nil")
	}
	return &Handler{projects: projects, blobs: blobs}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) error {
	if len(cmd.files) == 0 {
		return nil
	}
	projectID, err := h.projects.IDOf(ctx, cmd.TenantID(), cmd.ProjectKey())
	if err != nil {
		if apperr.Of(err) == apperr.NotFound {
			return fmt.Errorf("%w: %s: %w", sourcefile.ErrProjectNotFound, cmd.ProjectKey(), err)
		}
		return fmt.Errorf("id of project %s: %w", cmd.ProjectKey(), err)
	}
	for _, file := range cmd.files {
		if err := h.blobs.Save(ctx, projectID, cmd.Commit(), file.Path.String(), file.Content, file.Path.ContentType()); err != nil {
			return fmt.Errorf("save source %s: %w", file.Path, err)
		}
	}
	return nil
}
