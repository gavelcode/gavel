package ingestevidence

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	"github.com/usegavel/gavel/core/casefile/domain/repositories"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/shared/application/event"
)

type FileCoverageStore interface {
	Save(ctx context.Context, caseFileID string, entries []evidencedto.FileCoverage) error
}

type Handler struct {
	caseFiles    repositories.CaseFileRepository
	fileCoverage FileCoverageStore
}

type HandlerOption func(*Handler)

func WithFileCoverage(store FileCoverageStore) HandlerOption {
	return func(h *Handler) { h.fileCoverage = store }
}

func NewHandler(caseFiles repositories.CaseFileRepository, opts ...HandlerOption) *Handler {
	if caseFiles == nil {
		panic("ingestevidence: caseFiles repository must not be nil")
	}
	handler := &Handler{caseFiles: caseFiles}
	for _, opt := range opts {
		opt(handler)
	}
	return handler
}

const (
	maxAttempts   = 20
	maxRetryPause = 50 * time.Millisecond
)

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	tenantID, err := tenant.ParseTenantID(cmd.TenantID())
	if err != nil {
		return Result{}, fmt.Errorf("tenant id: %w", err)
	}
	caseFileID, err := valueobjects.ParseCaseFileID(cmd.CaseFileID())
	if err != nil {
		return Result{}, fmt.Errorf("case file id: %w", err)
	}

	collected := make([]evidence.Evidence, 0, len(cmd.Evidences()))
	ids := make([]string, 0, len(cmd.Evidences()))
	for index, e := range cmd.Evidences() {
		converted, err := evidencedto.EvidenceToDomain(e)
		if err != nil {
			return Result{}, fmt.Errorf("evidence[%d]: %w", index, err)
		}
		collected = append(collected, converted)
		ids = append(ids, converted.ID().String())
	}

	var lastConflict error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		events, err := h.attach(ctx, tenantID, caseFileID, collected)
		if err == nil {
			if err := h.saveFileCoverage(ctx, cmd); err != nil {
				return Result{}, err
			}
			return Result{EvidenceIDs: ids, Events: events}, nil
		}
		if !errors.Is(err, casefileagg.ErrConcurrentUpdate) {
			return Result{}, err
		}
		lastConflict = err
		if err := pauseBeforeRetry(ctx); err != nil {
			return Result{}, err
		}
	}
	return Result{}, lastConflict
}

func (h *Handler) saveFileCoverage(ctx context.Context, cmd Command) error {
	if h.fileCoverage == nil {
		return nil
	}
	for _, e := range cmd.Evidences() {
		if e.Coverage == nil || len(e.Coverage.ByFile) == 0 {
			continue
		}
		if err := h.fileCoverage.Save(ctx, cmd.CaseFileID(), e.Coverage.ByFile); err != nil {
			return fmt.Errorf("save file coverage: %w", err)
		}
	}
	return nil
}

func pauseBeforeRetry(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return fmt.Errorf("wait to retry: %w", ctx.Err())
	case <-time.After(rand.N(maxRetryPause)):
		return nil
	}
}

func (h *Handler) attach(ctx context.Context, tenantID tenant.TenantID, caseFileID valueobjects.CaseFileID, collected []evidence.Evidence) ([]event.Event, error) {
	caseFile, err := h.caseFiles.FindByID(ctx, tenantID, caseFileID)
	if err != nil {
		return nil, fmt.Errorf("load case file: %w", err)
	}

	now := time.Now().UTC()
	for index, ev := range collected {
		if err := caseFile.AddEvidence(ev, now); err != nil {
			return nil, fmt.Errorf("evidence[%d]: %w", index, err)
		}
	}

	events := caseFile.Events()
	caseFile.ClearEvents()

	if err := h.caseFiles.Save(ctx, caseFile); err != nil {
		return nil, fmt.Errorf("save case file: %w", err)
	}
	return event.EventsFromDomain(events), nil
}
