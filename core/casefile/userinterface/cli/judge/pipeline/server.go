package pipeline

import (
	"context"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
)

func RunServer(
	ctx context.Context,
	deps Deps,
	workspace string,
	collected collectevidence.Result,
	tenantID, projectID, projectName, commitSHA, branch string,
	startedAt time.Time,
	opts Options,
) (Result, error) {
	log := deps.Log.With("project", projectName)

	localResult, err := RunLocal(ctx, deps, workspace, collected, tenantID, projectID, projectName, commitSHA, branch, startedAt, opts)
	if err != nil {
		return Result{}, err
	}

	var sent sendtoserver.Result
	cmd, err := sendCommand(projectName, commitSHA, branch, collected, localResult, opts)
	if err == nil {
		sent, err = deps.Server.Execute(ctx, cmd)
	}
	if err != nil {
		if opts.RequireSubmit {
			return Result{}, fmt.Errorf("submit to server: %w", err)
		}
		log.WarnContext(ctx, "server submission failed", "error", err)
		localResult.ServerFailed = true
	}
	if sent.PleadingFailure != nil {
		log.WarnContext(ctx, "failed to file pleading", "error", sent.PleadingFailure)
	}

	log.DebugContext(ctx, "results submitted to server", "project", projectName)
	return localResult, nil
}

func sendCommand(
	projectName, commitSHA, branch string,
	collected collectevidence.Result,
	localResult Result,
	opts Options,
) (sendtoserver.Command, error) {
	sarifFiles := make([]sendtoserver.RawEvidence, 0, len(collected.RawSARIF))
	for _, raw := range collected.RawSARIF {
		sarifFiles = append(sarifFiles, sendtoserver.RawEvidence{Format: raw.Format, Source: raw.Source, Data: raw.Data, Provenance: raw.Provenance})
	}
	evidence := sendtoserver.Evidence{SARIF: sarifFiles, LCOV: collected.RawLCOV, Architecture: collected.ArchEvidence}

	verdict := sendtoserver.Verdict{Outcome: localResult.Verdict}
	for _, ruling := range localResult.Rulings {
		verdict.Rulings = append(verdict.Rulings, sendtoserver.Ruling{Subtype: ruling.Subtype, Passed: ruling.Passed, Detail: ruling.Detail})
	}

	counters := sendtoserver.Counters{
		FindingsCount:   localResult.FindingsCount,
		CoveragePercent: localResult.CoveragePercent,
		HasTracking:     localResult.Delta.HasPrevious,
		NewCount:        localResult.Delta.NewCount,
		ExistingCount:   localResult.Delta.ExistingCount,
		ResolvedCount:   localResult.Delta.FixedCount,
	}

	cmdOpts := []sendtoserver.CommandOption{
		sendtoserver.WithTargetPattern(opts.TargetPattern),
		sendtoserver.WithSourceFiles(opts.Workspace, localResult.Findings),
	}
	if opts.PRNumber > 0 {
		cmdOpts = append(cmdOpts, sendtoserver.WithPleading(sendtoserver.Pleading{
			Number:       opts.PRNumber,
			Title:        opts.PRTitle,
			Petitioner:   opts.PRAuthor,
			SourceBranch: opts.PRBranch,
		}))
	}
	if !opts.RequireSubmit {
		cmdOpts = append(cmdOpts, sendtoserver.WithPleadingAfterFailure())
	}
	cmd, err := sendtoserver.NewCommand(projectName, commitSHA, branch, evidence, verdict, counters, cmdOpts...)
	if err != nil {
		return sendtoserver.Command{}, fmt.Errorf("build submission: %w", err)
	}
	return cmd, nil
}
