package judgeworkspace

import (
	"context"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/submit"
	"github.com/usegavel/gavel/core/platform/domain/percent"
)

func runLocal(
	ctx context.Context,
	deps runDeps,
	workspace string,
	collected collectevidence.Result,
	tenantID, projectID, projectName, commitSHA, branch string,
	startedAt time.Time,
	opts runOptions,
) (ProjectResult, error) {
	cmd, err := submit.NewCommand(
		tenantID, projectID, commitSHA, branch,
		collected.Evidences,
		collected.Reported(),
		collected.CoverageByFile,
		opts.Quick,
		opts.Absolute,
		startedAt,
	)
	if err != nil {
		return ProjectResult{}, asItIs(err)
	}
	cmd = cmd.WithoutBaselineUpdate(opts.NoBaselineUpdate)
	if opts.PartOfTheProject {
		cmd = cmd.OverPartOfTheProject()
	} else if opts.TargetPattern != "" {
		cmd = cmd.LookingAt(opts.TargetPattern, opts.ExcludePatterns)
	}
	res, err := deps.Submit.Execute(ctx, cmd)
	if err != nil {
		return ProjectResult{}, asItIs(err)
	}

	if res.BaselineFailure != nil {
		return ProjectResult{}, fmt.Errorf("the run of %s was judged %s but its baseline was not recorded: %w", projectName, res.Verdict.Outcome, res.BaselineFailure)
	}

	result := mapSubmitResult(res, collected, projectName, opts)
	result.CommitSHA = commitSHA
	result.Branch = branch
	result.StartedAt = startedAt
	result.JudgedBy = JudgedByLocal
	result.FirstRun = result.FirstRun && deps.Server == nil
	return result, nil
}

func coverageDelta(current float64, previous *float64, quick bool) *float64 {
	if quick || previous == nil {
		return nil
	}
	change := percent.Figure(current).Minus(percent.Figure(*previous)).Float()
	return &change
}

func newViolationsOf(collected collectevidence.Result, delta finalize.Delta, absolute bool) ([]evidencedto.Violation, int) {
	if absolute {
		return collected.Violations, distinctViolations(collected.Violations)
	}
	return evidencedto.NewViolations(collected.Violations, delta.NewViolationIDs), len(delta.NewViolationIDs)
}

func distinctViolations(violations []evidencedto.Violation) int {
	ids := make(map[string]struct{}, len(violations))
	for _, violation := range violations {
		ids[violation.ID()] = struct{}{}
	}
	return len(ids)
}

func netChange(introduced, fixed int, compared bool) int {
	if !compared {
		return 0
	}
	return introduced - fixed
}

func mapSubmitResult(res submit.Result, collected collectevidence.Result, projectName string, opts runOptions) ProjectResult {
	violations, violationsCount := newViolationsOf(collected, res.Delta, opts.Absolute)
	return ProjectResult{
		Name:                   projectName,
		Verdict:                res.Verdict.Outcome,
		FindingsCount:          collected.FindingsCount,
		ViolationsCount:        violationsCount,
		CoveragePercent:        collected.CovPercent,
		CoverageSkipped:        opts.Quick,
		NewCodeCoveragePercent: collected.NCCPercent,
		NewCodeMeasured:        collected.NewCodeMeasured,
		CoverageByFile:         collected.CoverageByFile,
		PreviousCoverageByFile: res.Delta.PreviousFileCoverage,
		Rulings:                res.Verdict.Rulings,
		Findings:               collected.Findings,
		Violations:             violations,
		Delta: Delta{
			NewCount:                res.Delta.NewCount,
			FixedCount:              res.Delta.FixedCount,
			ExistingCount:           res.Delta.ExistingCount,
			NewFingerprints:         res.Delta.NewFingerprints,
			HasPrevious:             res.Delta.HasPrevious,
			HasPreviousFindings:     res.Delta.HasPreviousFindings,
			FindingsDelta:           netChange(res.Delta.NewCount, res.Delta.FixedCount, res.Delta.HasPreviousFindings),
			ViolationsDelta:         netChange(res.Delta.NewViolationsCount, res.Delta.FixedViolationsCount, res.Delta.HasArchPrevious),
			CoverageDelta:           coverageDelta(collected.CovPercent, res.Delta.PreviousCoveragePercent, opts.Quick || collected.NoCoverageData || collected.CoverageEmpty),
			NewViolationsCount:      res.Delta.NewViolationsCount,
			FixedViolationsCount:    res.Delta.FixedViolationsCount,
			ExistingViolationsCount: res.Delta.ExistingViolationsCount,
			NewViolationIDs:         res.Delta.NewViolationIDs,
			HasArchPrevious:         res.Delta.HasArchPrevious,
		},
		Newness:                   newnessOf(collected, res.Delta, opts.Absolute),
		FirstRun:                  res.BaselineCreated,
		RawSARIFDocs:              collected.SARIFDocs,
		RawLCOV:                   collected.RawLCOV,
		BuildWarning:              collected.BuildWarning,
		CoverageNotes:             notesOf(collected),
		NoCoverageData:            collected.NoCoverageData || collected.CoverageEmpty,
		CoverageLostToFailedTests: collected.CoverageWarning == collectevidence.CoverageWarningTestsFailed && collected.NoCoverageData,
		UnanalyzedTools:           collected.UnanalyzedTools,
		ReportedTools:             collected.ReportedTools,
		ToolFailures:              evidencedto.ExtractToolFailures(collected.Evidences),

		ArchitectureCollected: architectureCollectedIn(collected),
	}
}
