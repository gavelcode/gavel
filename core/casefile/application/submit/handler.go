package submit

import (
	"context"
	"fmt"
	"io"
	"log/slog"

	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	"github.com/usegavel/gavel/core/casefile/application/recordbaseline"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
)

type Handler struct {
	createCF *createcasefile.Handler
	ingestEv *ingestevidence.Handler
	finalize *finalize.Handler
	recorder *recordbaseline.Handler
	log      *slog.Logger
}

type HandlerOption func(*Handler)

func WithLogger(log *slog.Logger) HandlerOption {
	return func(h *Handler) { h.log = log }
}

func NewHandler(
	createCF *createcasefile.Handler,
	ingestEv *ingestevidence.Handler,
	finalizeH *finalize.Handler,
	recorder *recordbaseline.Handler,
	opts ...HandlerOption,
) *Handler {
	if createCF == nil {
		panic("submit: createCF handler must not be nil")
	}
	if ingestEv == nil {
		panic("submit: ingestEv handler must not be nil")
	}
	if finalizeH == nil {
		panic("submit: finalize handler must not be nil")
	}
	if recorder == nil {
		panic("submit: recordbaseline handler must not be nil")
	}
	handler := &Handler{createCF: createCF, ingestEv: ingestEv, finalize: finalizeH, recorder: recorder, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	for _, opt := range opts {
		opt(handler)
	}
	return handler
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	var created []createcasefile.Option
	if cmd.Absolute() {
		created = append(created, createcasefile.WithAbsolute())
	}
	createCmd, err := createcasefile.NewCommand(cmd.TenantID().String(), cmd.ProjectID().String(), cmd.CommitSHA(), cmd.Branch(), cmd.StartedAt(), created...)
	if err != nil {
		return Result{}, fmt.Errorf("create case file: %w", err)
	}
	createRes, err := h.createCF.Execute(ctx, createCmd)
	if err != nil {
		return Result{}, fmt.Errorf("create case file: %w", err)
	}

	ingestCmd, err := ingestevidence.NewCommand(cmd.TenantID().String(), createRes.CaseFileID, cmd.Evidences())
	if err != nil {
		return Result{}, fmt.Errorf("ingest evidence: %w", err)
	}
	if _, err := h.ingestEv.Execute(ctx, ingestCmd); err != nil {
		return Result{}, fmt.Errorf("ingest evidence: %w", err)
	}

	var finalized []finalize.Option
	if cmd.PartOfTheProject() {
		finalized = append(finalized, finalize.OverPartOfTheProject())
	}
	if cmd.Quick() {
		finalized = append(finalized, finalize.OnTheEvidenceAtHand())
	}
	finalizeCmd, err := finalize.NewCommand(cmd.TenantID().String(), createRes.CaseFileID, cmd.Reported(), finalized...)
	if err != nil {
		return Result{}, fmt.Errorf("finalize: %w", err)
	}
	finalizeRes, err := h.finalize.Execute(ctx, finalizeCmd)
	if err != nil {
		return Result{}, fmt.Errorf("finalize: %w", err)
	}

	baselineCreated := false
	if !cmd.NoBaselineUpdate() {
		baselineCreated = h.recordBaseline(ctx, cmd, finalizeRes.CaseFileID)
	}

	return Result{
		CaseFileID: finalizeRes.CaseFileID,
		Verdict:    finalizeRes.Verdict,
		Counters:   finalizeRes.Counters,
		Delta:      finalizeRes.Delta,
		Events:     finalizeRes.Events,

		BaselineCreated: baselineCreated,
	}, nil
}

func (h *Handler) recordBaseline(ctx context.Context, cmd Command, caseFileID string) bool {
	opts := []recordbaseline.Option{recordbaseline.WithFileCoverage(toFileCoverage(cmd.FileCoverage()))}
	if cmd.Quick() || cmd.Reported().CoverageUnmeasured() {
		opts = append(opts, recordbaseline.WithUnmeasuredCoverage())
	}
	recordCmd, err := recordbaseline.NewCommand(cmd.TenantID().String(), caseFileID, opts...)
	if err != nil {
		h.log.WarnContext(ctx, "baseline not recorded", "error", err)
		return false
	}
	res, err := h.recorder.Execute(ctx, recordCmd)
	if err != nil {
		h.log.WarnContext(ctx, "baseline not recorded", "error", err)
		return false
	}
	return res.BaselineCreated
}

func toFileCoverage(dtos []evidencedto.FileCoverage) []standing.FileCoverage {
	if len(dtos) == 0 {
		return nil
	}
	files := make([]standing.FileCoverage, 0, len(dtos))
	for _, fc := range dtos {
		file, err := standing.NewFileCoverage(fc.FilePath, fc.Covered, fc.Uncovered)
		if err != nil {
			continue
		}
		files = append(files, file)
	}
	return files
}
