package submit

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
)

type Handler struct {
	createCF *createcasefile.Handler
	ingestEv *ingestevidence.Handler
	finalize *finalize.Handler
}

func NewHandler(
	createCF *createcasefile.Handler,
	ingestEv *ingestevidence.Handler,
	finalizeH *finalize.Handler,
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
	return &Handler{createCF: createCF, ingestEv: ingestEv, finalize: finalizeH}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	createCmd, err := createcasefile.NewCommand(cmd.TenantID(), cmd.ProjectID(), cmd.CommitSHA(), cmd.Branch(), cmd.StartedAt())
	if err != nil {
		return Result{}, fmt.Errorf("create case file: %w", err)
	}
	createRes, err := h.createCF.Execute(ctx, createCmd)
	if err != nil {
		return Result{}, fmt.Errorf("create case file: %w", err)
	}

	ingestCmd, err := ingestevidence.NewCommand(cmd.TenantID(), createRes.CaseFileID, cmd.Evidences())
	if err != nil {
		return Result{}, fmt.Errorf("ingest evidence: %w", err)
	}
	if _, err := h.ingestEv.Execute(ctx, ingestCmd); err != nil {
		return Result{}, fmt.Errorf("ingest evidence: %w", err)
	}

	finalizeOpts := []finalize.Option{
		finalize.WithFingerprints(cmd.Fingerprints()),
		finalize.WithArchIDs(cmd.ArchIDs()),
		finalize.WithArchDelta(cmd.ArchDelta()),
		finalize.WithFileCoverage(toFileCoverage(cmd.FileCoverage())),
		finalize.WithQuick(cmd.Quick()),
		finalize.WithAbsolute(cmd.Absolute()),
		finalize.WithoutBaselineUpdate(cmd.NoBaselineUpdate()),
	}
	if reason := cmd.UnmeasuredCoverage(); reason != nil {
		finalizeOpts = append(finalizeOpts, finalize.WithUnmeasuredCoverage(*reason))
	}
	if reason := cmd.UnmeasuredNewCode(); reason != nil {
		finalizeOpts = append(finalizeOpts, finalize.WithUnmeasuredNewCode(*reason))
	}
	if result := cmd.TestResult(); result != nil {
		finalizeOpts = append(finalizeOpts, finalize.WithTestResult(*result))
	}
	finalizeCmd, err := finalize.NewCommand(cmd.TenantID(), createRes.CaseFileID, finalizeOpts...)
	if err != nil {
		return Result{}, fmt.Errorf("finalize: %w", err)
	}
	finalizeRes, err := h.finalize.Execute(ctx, finalizeCmd)
	if err != nil {
		return Result{}, fmt.Errorf("finalize: %w", err)
	}

	return Result{
		CaseFileID: finalizeRes.CaseFileID,
		Verdict:    finalizeRes.Verdict,
		Counters:   finalizeRes.Counters,
		Delta:      finalizeRes.Delta,
		Events:     finalizeRes.Events,

		BaselineCreated: finalizeRes.BaselineCreated,
	}, nil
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
