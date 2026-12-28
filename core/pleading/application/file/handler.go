package file

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/platform/application/event"
	"github.com/usegavel/gavel/core/pleading/application/projectids"
	pleadingagg "github.com/usegavel/gavel/core/pleading/domain/aggregates"
	pleadingrepo "github.com/usegavel/gavel/core/pleading/domain/repositories"
)

const MaxAttempts = 30

type Handler struct {
	pleadings pleadingrepo.PleadingRepository
	runs      JudgedRuns
	projects  projectids.ProjectIDs
}

func NewHandler(pleadings pleadingrepo.PleadingRepository, runs JudgedRuns, projects projectids.ProjectIDs) *Handler {
	if pleadings == nil {
		panic("file: pleadings repository must not be nil")
	}
	if runs == nil {
		panic("file: judged runs must not be nil")
	}
	if projects == nil {
		panic("file: projects must not be nil")
	}
	return &Handler{pleadings: pleadings, runs: runs, projects: projects}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	projectID := cmd.ProjectID()
	if !cmd.ProjectKey().IsZero() {
		var err error
		projectID, err = h.projects.IDOf(ctx, cmd.TenantID(), cmd.ProjectKey())
		if err != nil {
			return Result{}, fmt.Errorf("id of project %s: %w", cmd.ProjectKey(), err)
		}
	}
	run, judged, err := h.runs.JudgedRunOf(ctx, cmd.TenantID(), projectID, cmd.Commit(), cmd.RunBranch())
	if err != nil {
		return Result{}, fmt.Errorf("find the judged run of commit %s on branch %s: %w", cmd.Commit(), cmd.RunBranch(), err)
	}
	if !judged {
		return Result{}, noJudgedRun(cmd.Commit().String(), cmd.RunBranch().String())
	}

	var lastConflict error
	for attempt := 0; attempt < MaxAttempts; attempt++ {
		now := time.Now().UTC()
		created := false
		pleading, err := h.pleadings.FindByNumber(ctx, cmd.TenantID(), projectID, cmd.Number())
		switch {
		case errors.Is(err, pleadingagg.ErrPleadingNotFound):
			pleading, err = pleadingagg.FilePleading(cmd.TenantID(), projectID, cmd.Number(), cmd.Proposal(), run, now)
			if err != nil {
				return Result{}, fmt.Errorf("file pull request %d: %w", cmd.Number().Int(), err)
			}
			created = true
		case err != nil:
			return Result{}, fmt.Errorf("load pleading %d: %w", cmd.Number().Int(), err)
		default:
			changed, amendErr := pleading.Amend(cmd.Proposal(), run, now)
			if amendErr != nil {
				return Result{}, fmt.Errorf("amend pull request %d: %w", cmd.Number().Int(), amendErr)
			}
			if !changed {
				return Result{PleadingID: pleading.ID().String()}, nil
			}
		}

		events := pleading.Events()
		pleading.ClearEvents()
		saveErr := h.pleadings.Save(ctx, pleading)
		if saveErr == nil {
			return Result{PleadingID: pleading.ID().String(), Created: created, Events: event.EventsFromDomain(events)}, nil
		}
		if !errors.Is(saveErr, pleadingagg.ErrConcurrentUpdate) && (!created || !errors.Is(saveErr, pleadingagg.ErrNumberTaken)) {
			return Result{}, fmt.Errorf("save pleading %d: %w", cmd.Number().Int(), saveErr)
		}
		lastConflict = saveErr
	}
	return Result{}, fmt.Errorf("save pleading %d after %d attempts: %w", cmd.Number().Int(), MaxAttempts, lastConflict)
}
