package pipeline

import (
	"context"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/submit"
)

func RunLocal(
	ctx context.Context,
	deps Deps,
	workspace string,
	collected collectevidence.Result,
	tenantID, projectID, projectName, commitSHA, branch string,
	startedAt time.Time,
	opts Options,
) (Result, error) {
	cmd, err := submit.NewCommand(
		tenantID, projectID, commitSHA, branch,
		collected.Evidences,
		collected.Fingerprints,
		collected.ArchIDs,
		finalize.ArchDeltaInput{
			NewCount:      collected.ArchDelta.NewCount,
			FixedCount:    collected.ArchDelta.FixedCount,
			ExistingCount: collected.ArchDelta.ExistingCount,
			NewIDs:        collected.ArchDelta.NewIDs,
		},
		collected.CoverageByFile,
		opts.Quick,
		opts.Absolute,
		startedAt,
	)
	if err != nil {
		return Result{}, err
	}
	cmd = cmd.WithoutBaselineUpdate(opts.NoBaselineUpdate)
	if result, known := collected.TestResult(); known {
		cmd = cmd.WithTestResult(result)
	}
	if reason, unmeasured := collected.UnmeasuredCoverage(); unmeasured {
		cmd = cmd.WithUnmeasuredCoverage(reason)
	}

	if reason, unmeasured := collected.UnmeasuredNewCode(); unmeasured {
		cmd = cmd.WithUnmeasuredNewCode(reason)
	}

	res, err := deps.Submit.Execute(ctx, cmd)
	if err != nil {
		return Result{}, err
	}

	result := mapSubmitResult(res, collected, projectName, opts)
	result.CommitSHA = commitSHA
	result.Branch = branch
	result.StartedAt = startedAt
	return result, nil
}

func coverageDelta(current float64, previous *float64, quick bool) float64 {
	if quick || previous == nil {
		return 0
	}
	return current - *previous
}

func mapSubmitResult(res submit.Result, collected collectevidence.Result, projectName string, opts Options) Result {
	return Result{
		Name:                   projectName,
		Verdict:                res.Verdict.Outcome,
		FindingsCount:          collected.FindingsCount,
		ViolationsCount:        collected.ViolationsCount,
		CoveragePercent:        collected.CovPercent,
		CoverageSkipped:        opts.Quick,
		NewCodeCoveragePercent: collected.NCCPercent,
		CoverageByFile:         collected.CoverageByFile,
		PreviousCoverageByFile: res.Delta.PreviousFileCoverage,
		Rulings:                res.Verdict.Rulings,
		Findings:               collected.Findings,
		Violations:             collected.Violations,
		Delta: Delta{
			NewCount:                res.Delta.NewCount,
			FixedCount:              res.Delta.FixedCount,
			ExistingCount:           res.Delta.ExistingCount,
			NewFingerprints:         res.Delta.NewFingerprints,
			HasPrevious:             res.Delta.HasPrevious,
			CoverageDelta:           coverageDelta(collected.CovPercent, res.Delta.PreviousCoveragePercent, opts.Quick || collected.NoCoverageData),
			NewViolationsCount:      res.Delta.NewViolationsCount,
			FixedViolationsCount:    res.Delta.FixedViolationsCount,
			ExistingViolationsCount: res.Delta.ExistingViolationsCount,
			NewViolationIDs:         res.Delta.NewViolationIDs,
			HasArchPrevious:         res.Delta.HasArchPrevious,
		},
		FirstRun:        res.BaselineCreated,
		RawSARIFDocs:    collected.SARIFDocs,
		RawLCOV:         collected.RawLCOV,
		BuildWarning:    collected.BuildWarning,
		CoverageWarning: coverageWarningMessage(collected.CoverageWarning, collected.NoCoverageData),
		NoCoverageData:  collected.NoCoverageData,
		UnanalyzedTools: collected.UnanalyzedTools,
		ToolFailures:    evidencedto.ExtractToolFailures(collected.Evidences),
	}
}
