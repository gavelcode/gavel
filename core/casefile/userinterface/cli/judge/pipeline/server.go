package pipeline

import (
	"context"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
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

	compareOpts := opts
	compareOpts.NoBaselineUpdate = true
	compared, err := RunLocal(ctx, deps, workspace, collected, tenantID, projectID, projectName, commitSHA, branch, startedAt, compareOpts)
	if err != nil {
		return Result{}, err
	}

	cmd, err := sendCommand(projectName, commitSHA, branch, collected, compared, opts)
	if err != nil {
		return Result{}, err
	}
	sent, err := deps.Server.Execute(ctx, cmd)
	if err != nil {
		return Result{}, fmt.Errorf("the quality gate of %s could not judge the run: %w", opts.ServerURL, err)
	}
	if sent.PleadingFailure != nil {
		log.WarnContext(ctx, "failed to file pleading", "error", sent.PleadingFailure)
	}
	if sent.ServerDefaultBranch != "" {
		log.WarnContext(ctx, "the default branch on the server differs from gavel.yaml; the server's one is used to judge",
			"server", sent.ServerDefaultBranch, "gavel.yaml", opts.DefaultBranch, "change it with", "PUT /api/v1/projects/"+projectName+"/default-branch")
	}

	log.DebugContext(ctx, "run judged by the server", "outcome", sent.Judgement.Verdict.Outcome)
	delegated := judgedByServer(compared, sent.Judgement, opts)
	delegated.GateAdopted = sent.GateAdopted
	return delegated, nil
}

func judgedByServer(compared Result, judgement sendtoserver.Judgement, opts Options) Result {
	compared.Verdict = judgement.Verdict.Outcome
	compared.Rulings = make([]finalize.RulingView, 0, len(judgement.Verdict.Rulings))
	for _, ruling := range judgement.Verdict.Rulings {
		compared.Rulings = append(compared.Rulings, finalize.RulingView{Subtype: ruling.Subtype, Passed: ruling.Passed, Detail: ruling.Detail})
	}
	compared.FirstRun = false
	compared.JudgedBy = JudgedByServer
	compared.ServerURL = opts.ServerURL
	return compared
}

func sendCommand(
	projectName, commitSHA, branch string,
	collected collectevidence.Result,
	compared Result,
	opts Options,
) (sendtoserver.Command, error) {
	cmdOpts := []sendtoserver.CommandOption{
		sendtoserver.WithTargetPattern(opts.TargetPattern),
		sendtoserver.WithDefaultBranch(opts.DefaultBranch),
		sendtoserver.WithGate(opts.Gate),
		sendtoserver.WithSourceFiles(opts.Workspace, compared.Findings),
	}
	if opts.Absolute {
		cmdOpts = append(cmdOpts, sendtoserver.WithAbsolute())
	}
	if opts.PRNumber > 0 {
		cmdOpts = append(cmdOpts, sendtoserver.WithPleading(sendtoserver.Pleading{
			Number:       opts.PRNumber,
			Title:        opts.PRTitle,
			Petitioner:   opts.PRAuthor,
			SourceBranch: opts.PRBranch,
		}))
	}
	cmd, err := sendtoserver.NewCommand(projectName, commitSHA, branch, evidencesToSend(collected), reportOf(collected), cmdOpts...)
	if err != nil {
		return sendtoserver.Command{}, fmt.Errorf("build submission: %w", err)
	}
	return cmd, nil
}

func evidencesToSend(collected collectevidence.Result) []evidencedto.Evidence {
	sent := make([]evidencedto.Evidence, 0, len(collected.Evidences)+1)
	for _, evidence := range collected.Evidences {
		if evidence.Subtype == "architecture" && collected.ArchEvidence != nil {
			continue
		}
		sent = append(sent, evidence)
	}
	if collected.ArchEvidence != nil {
		sent = append(sent, *collected.ArchEvidence)
	}
	return sent
}

func reportOf(collected collectevidence.Result) sendtoserver.Report {
	report := sendtoserver.Report{Tests: "not_run", NewCodeGap: collected.NewCodeUnmeasured}
	switch collected.Tests {
	case collectevidence.TestsPassed:
		report.Tests = "passed"
	case collectevidence.TestsFailed:
		report.Tests = "failed"
	case collectevidence.TestsIncomplete:
		report.Tests = "incomplete"
	case collectevidence.TestsNotRun:
	}
	if !collected.NoCoverageData {
		return report
	}
	switch collected.CoverageWarning {
	case collectevidence.CoverageWarningTestsFailed:
		report.CoverageGap = "tests_failed"
	case collectevidence.CoverageWarningNoTests:
		report.CoverageGap = "no_tests"
	case collectevidence.CoverageWarningNone, collectevidence.CoverageWarningPartial:
		report.CoverageGap = "no_data"
	}
	return report
}
