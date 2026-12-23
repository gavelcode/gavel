package createcasefile

import (
	"context"
	"fmt"
	"time"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilerepo "github.com/usegavel/gavel/core/casefile/domain/repositories"
	"github.com/usegavel/gavel/core/casefile/domain/services"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/shared/application/event"
)

type Handler struct {
	caseFiles casefilerepo.CaseFileRepository
	policies  services.JudgingPolicies
}

func NewHandler(caseFiles casefilerepo.CaseFileRepository, policies services.JudgingPolicies) *Handler {
	if caseFiles == nil {
		panic("createcasefile: caseFiles repository must not be nil")
	}
	if policies == nil {
		panic("createcasefile: judging policies must not be nil")
	}
	return &Handler{caseFiles: caseFiles, policies: policies}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	tenantID, err := tenant.ParseTenantID(cmd.TenantID())
	if err != nil {
		return Result{}, fmt.Errorf("tenant id: %w", err)
	}

	projectID, err := projectvo.ParseProjectID(cmd.ProjectID())
	if err != nil {
		return Result{}, fmt.Errorf("project id: %w", err)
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
	caseFile, err := casefileagg.NewCaseFile(tenantID, projectID, commitSHA, branch, cmd.StartedAt(), time.Now().UTC(), opened...)
	if err != nil {
		return Result{}, fmt.Errorf("new case file: %w", err)
	}

	events := caseFile.Events()
	caseFile.ClearEvents()

	if err := h.caseFiles.Save(ctx, caseFile); err != nil {
		return Result{}, fmt.Errorf("save case file: %w", err)
	}

	return Result{
		CaseFileID: caseFile.ID().String(),
		Events:     event.EventsFromDomain(events),
	}, nil
}
