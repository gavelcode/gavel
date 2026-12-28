package createcasefile

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/checkgavelspace"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilerepo "github.com/usegavel/gavel/core/casefile/domain/repositories"
	"github.com/usegavel/gavel/core/casefile/domain/services"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/application/event"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Handler struct {
	caseFiles   casefilerepo.CaseFileRepository
	policies    services.JudgingPolicies
	gavelspaces checkgavelspace.Checker
	log         *slog.Logger
}

type HandlerOption func(*Handler)

func WithLogger(log *slog.Logger) HandlerOption {
	return func(h *Handler) { h.log = log }
}

func NewHandler(caseFiles casefilerepo.CaseFileRepository, policies services.JudgingPolicies, gavelspaces checkgavelspace.Checker, opts ...HandlerOption) *Handler {
	if caseFiles == nil {
		panic("createcasefile: caseFiles repository must not be nil")
	}
	if policies == nil {
		panic("createcasefile: judging policies must not be nil")
	}
	if gavelspaces == nil {
		panic("createcasefile: gavelspace check must not be nil")
	}
	handler := &Handler{caseFiles: caseFiles, policies: policies, gavelspaces: gavelspaces, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	for _, opt := range opts {
		opt(handler)
	}
	return handler
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	tenantID := cmd.TenantID()

	projectID := cmd.ProjectID()
	if name, given := cmd.Gavelspace(); given {
		check, err := checkgavelspace.NewQuery(tenantID.String(), projectID.String(), name)
		if err != nil {
			return Result{}, fmt.Errorf("gavelspace of the run: %w", err)
		}
		if err := h.gavelspaces.Execute(ctx, check); err != nil {
			return Result{}, fmt.Errorf("check the gavelspace of the run: %w", err)
		}
	}
	if _, err := h.policies.ForProject(ctx, tenantID, projectID); err != nil {
		return Result{}, fmt.Errorf("load judging policy: %w", err)
	}

	commitSHA, err := casefilevo.NewCommitSHA(cmd.CommitSHA())
	if err != nil {
		return Result{}, fmt.Errorf("new case file: %w", err)
	}
	branch, err := casefilevo.NewBranch(cmd.Branch())
	if err != nil {
		return Result{}, fmt.Errorf("new case file: %w", err)
	}

	var opened []casefileagg.Option
	if cmd.Absolute() {
		opened = append(opened, casefileagg.Absolute())
	}
	if scope, looked := cmd.Scope(); looked {
		opened = append(opened, casefileagg.LookingAt(scope))
	}
	firstSeen, seenBefore, err := h.caseFiles.CommitSeenAt(ctx, tenantID, projectID, commitSHA, branch)
	if err != nil {
		return Result{}, fmt.Errorf("find when the commit was first seen: %w", err)
	}
	if seenBefore {
		opened = append(opened, casefileagg.CommitFirstSeenAt(firstSeen))
	}
	now := time.Now().UTC()
	caseFile, err := casefileagg.NewCaseFile(tenantID, projectID, commitSHA, branch, cmd.StartedAt(), now, opened...)
	if err != nil {
		return Result{}, fmt.Errorf("new case file: %w", err)
	}

	events := caseFile.Events()
	caseFile.ClearEvents()

	if err := h.caseFiles.Save(ctx, caseFile); err != nil {
		return Result{}, fmt.Errorf("save case file: %w", err)
	}

	h.deleteAbandonedRuns(ctx, tenantID, projectID, now)

	return Result{
		CaseFileID: caseFile.ID().String(),
		Events:     event.EventsFromDomain(events),
	}, nil
}

func (h *Handler) deleteAbandonedRuns(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, now time.Time) {
	deadline, err := casefilevo.NewAbandonmentDeadline(now)
	if err == nil {
		err = h.caseFiles.DeleteAbandonedRuns(ctx, tenantID, projectID, deadline)
	}
	if err != nil {
		h.log.WarnContext(ctx, "could not delete the abandoned runs of the project",
			"project_id", projectID.String(), "error", err)
	}
}
