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
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/application/event"
)

type FileCoverageStore interface {
	Save(ctx context.Context, caseFileID valueobjects.CaseFileID, entries []evidencedto.FileCoverage) error
	SaveMissing(ctx context.Context, caseFileID valueobjects.CaseFileID, entries []evidencedto.FileCoverage) error
}

type DiscardedFileCoverage struct{}

func (DiscardedFileCoverage) Save(context.Context, valueobjects.CaseFileID, []evidencedto.FileCoverage) error {
	return nil
}

func (DiscardedFileCoverage) SaveMissing(context.Context, valueobjects.CaseFileID, []evidencedto.FileCoverage) error {
	return nil
}

type Handler struct {
	caseFiles    repositories.CaseFileRepository
	fileCoverage FileCoverageStore
}

func NewHandler(caseFiles repositories.CaseFileRepository, fileCoverage FileCoverageStore) *Handler {
	if caseFiles == nil {
		panic("ingestevidence: caseFiles repository must not be nil")
	}
	if fileCoverage == nil {
		panic("ingestevidence: file coverage store must not be nil")
	}
	return &Handler{caseFiles: caseFiles, fileCoverage: fileCoverage}
}

const (
	maxAttempts   = 20
	maxRetryPause = 50 * time.Millisecond
)

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	tenantID := cmd.TenantID()
	caseFileID := cmd.CaseFileID()

	collected := make([]casefileagg.Evidence, 0, len(cmd.Evidences()))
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
		events, alreadyHeld, err := h.attach(ctx, tenantID, caseFileID, collected)
		if err == nil {
			if err := h.saveFileCoverage(ctx, cmd, alreadyHeld); err != nil {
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

func (h *Handler) saveFileCoverage(ctx context.Context, cmd Command, alreadyHeld []bool) error {
	for index, received := range cmd.Evidences() {
		if received.Coverage == nil || len(received.Coverage.ByFile) == 0 {
			continue
		}
		save := h.fileCoverage.Save
		if alreadyHeld[index] {
			save = h.fileCoverage.SaveMissing
		}
		if err := save(ctx, cmd.CaseFileID(), received.Coverage.ByFile); err != nil {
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

func (h *Handler) attach(ctx context.Context, tenantID tenant.TenantID, caseFileID valueobjects.CaseFileID, collected []casefileagg.Evidence) ([]event.Event, []bool, error) {
	caseFile, err := h.caseFiles.FindByID(ctx, tenantID, caseFileID)
	if err != nil {
		return nil, nil, fmt.Errorf("load case file: %w", err)
	}

	now := time.Now().UTC()
	alreadyHeld := make([]bool, 0, len(collected))
	for index, ev := range collected {
		alreadyHeld = append(alreadyHeld, caseFile.HoldsEvidence(ev.ID()))
		if err := caseFile.AddEvidence(ev, now); err != nil {
			return nil, nil, fmt.Errorf("evidence[%d]: %w", index, err)
		}
	}

	events := caseFile.Events()
	caseFile.ClearEvents()

	if err := h.caseFiles.Save(ctx, caseFile); err != nil {
		return nil, nil, fmt.Errorf("save case file: %w", err)
	}
	return event.EventsFromDomain(events), alreadyHeld, nil
}
