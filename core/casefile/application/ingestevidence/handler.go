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
	Within(ctx context.Context, work func(ctx context.Context) error) error
	Save(ctx context.Context, caseFileID valueobjects.CaseFileID, entries []CoveredFile) error
}

type DiscardedFileCoverage struct{}

func (DiscardedFileCoverage) Save(context.Context, valueobjects.CaseFileID, []CoveredFile) error {
	return nil
}

func (DiscardedFileCoverage) Within(ctx context.Context, work func(ctx context.Context) error) error {
	return work(ctx)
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
		prepared, alreadyHeld, err := h.prepare(ctx, tenantID, caseFileID, collected)
		if err == nil {
			err = h.fileCoverage.Within(ctx, func(inside context.Context) error {
				if err := h.caseFiles.Save(inside, prepared.caseFile); err != nil {
					return fmt.Errorf("save case file: %w", err)
				}
				return h.saveFileCoverage(inside, cmd, alreadyHeld)
			})
		}
		if err == nil {
			return Result{EvidenceIDs: ids, Events: prepared.events}, nil
		}
		if !errors.Is(err, casefileagg.ErrConcurrentUpdate) {
			return Result{}, fmt.Errorf("store the evidence and its files: %w", err)
		}
		lastConflict = err
		if err := pauseBeforeRetry(ctx); err != nil {
			return Result{}, err
		}
	}
	return Result{}, lastConflict
}

func (h *Handler) saveFileCoverage(ctx context.Context, cmd Command, alreadyHeld []bool) error {
	for index := range cmd.Evidences() {
		files := cmd.coveredFilesOfEvidence(index)
		if len(files) == 0 || alreadyHeld[index] {
			continue
		}
		if err := h.fileCoverage.Save(ctx, cmd.CaseFileID(), files); err != nil {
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

type prepared struct {
	caseFile casefileagg.CaseFile
	events   []event.Event
}

func (h *Handler) prepare(ctx context.Context, tenantID tenant.TenantID, caseFileID valueobjects.CaseFileID, collected []casefileagg.Evidence) (prepared, []bool, error) {
	caseFile, err := h.caseFiles.FindByID(ctx, tenantID, caseFileID)
	if err != nil {
		return prepared{}, nil, fmt.Errorf("load case file: %w", err)
	}

	now := time.Now().UTC()
	alreadyHeld := make([]bool, 0, len(collected))
	for index, ev := range collected {
		alreadyHeld = append(alreadyHeld, caseFile.HoldsEvidence(ev.ID()))
		if err := caseFile.AddEvidence(ev, now); err != nil {
			return prepared{}, nil, fmt.Errorf("evidence[%d]: %w", index, err)
		}
	}

	events := caseFile.Events()
	caseFile.ClearEvents()
	return prepared{caseFile: caseFile, events: event.EventsFromDomain(events)}, alreadyHeld, nil
}
