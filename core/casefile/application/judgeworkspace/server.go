package judgeworkspace

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
)

func runServer(
	ctx context.Context,
	deps runDeps,
	workspace string,
	collected collectevidence.Result,
	tenantID, projectID, projectName, commitSHA, branch string,
	startedAt time.Time,
	opts runOptions,
) (ProjectResult, error) {
	log := deps.Log.With("project", projectName)

	compareOpts := opts
	compareOpts.NoBaselineUpdate = true
	compared, err := runLocal(ctx, deps, workspace, collected, tenantID, projectID, projectName, commitSHA, branch, startedAt, compareOpts)
	if err != nil {
		return ProjectResult{}, err
	}

	notFiled := pullRequestNotFiled(opts, true, branch)
	if notFiled != "" {
		opts.PRNumber = 0
	}

	cmd, err := sendCommand(projectName, commitSHA, branch, startedAt, collected, compared, opts)
	if err != nil {
		return ProjectResult{}, err
	}
	sent, err := deps.Server.Execute(ctx, cmd)
	if err != nil {
		return ProjectResult{}, ServerCouldNotJudgeError{Server: opts.ServerURL, Cause: err}
	}
	if sent.ServerDefaultBranch != "" {
		deps.Notices.DefaultBranchDiffers(ctx, projectName, DefaultBranchDifference{ProjectKey: opts.ProjectKey, Server: sent.ServerDefaultBranch, Declared: opts.DefaultBranch})
	}

	log.DebugContext(ctx, "run judged by the server", "outcome", sent.Judgement.Verdict.Outcome)
	delegated := judgedByServer(compared, sent.Judgement, opts)
	if sent.PleadingFailure != nil {
		delegated.PullRequestNotFiled = whyNotFiled(sent.PleadingFailure)
	} else {
		delegated.PullRequestNotFiled = notFiled
	}
	delegated.GateAdopted = sent.GateAdopted
	return delegated, nil
}

type ServerCouldNotJudgeError struct {
	Server string
	Cause  error
}

func (e ServerCouldNotJudgeError) Error() string {
	return fmt.Sprintf("the quality gate of %s could not judge the run: %v", e.Server, e.Cause)
}

func (e ServerCouldNotJudgeError) Unwrap() error { return e.Cause }

func judgedByServer(compared ProjectResult, judgement sendtoserver.Judgement, opts runOptions) ProjectResult {
	compared.Verdict = judgement.Verdict.Outcome
	compared.Rulings = make([]finalize.RulingView, 0, len(judgement.Verdict.Rulings))
	for _, ruling := range judgement.Verdict.Rulings {
		compared.Rulings = append(compared.Rulings, finalize.RulingView{Subtype: ruling.Subtype, Passed: ruling.Passed, Detail: ruling.Detail, State: ruling.State, FailedForWhatIsNew: verdict.RunOf(opts.Absolute).FailedForWhatIsNew(failedForWhatIsNew(ruling))})
	}
	compared.FirstRun = false
	compared.JudgedBy = JudgedByServer
	compared.ServerURL = opts.ServerURL
	return compared
}

func sendCommand(
	projectName, commitSHA, branch string,
	startedAt time.Time,
	collected collectevidence.Result,
	compared ProjectResult,
	opts runOptions,
) (sendtoserver.Command, error) {
	cmdOpts := []sendtoserver.CommandOption{
		sendtoserver.WithProjectName(projectName),
		sendtoserver.WithTargetPattern(opts.TargetPattern),
		sendtoserver.WithDefaultBranch(opts.DefaultBranch),
		sendtoserver.WithGate(opts.Gate),
		sendtoserver.WithSourceFiles(opts.Workspace, compared.Findings),
	}
	if opts.Absolute {
		cmdOpts = append(cmdOpts, sendtoserver.WithAbsolute())
	}
	if opts.TargetPattern != "" {
		cmdOpts = append(cmdOpts, sendtoserver.WithScope(opts.TargetPattern, opts.ExcludePatterns))
	}
	if opts.PRNumber > 0 {
		sourceBranch := opts.PRBranch
		if sourceBranch == "" {
			sourceBranch = branch
		}
		cmdOpts = append(cmdOpts, sendtoserver.WithPleading(sendtoserver.Pleading{
			Number:       opts.PRNumber,
			Title:        opts.PRTitle,
			Petitioner:   opts.PRAuthor,
			SourceBranch: sourceBranch,
			TargetBranch: opts.PRTarget,
		}))
	}
	cmd, err := sendtoserver.NewCommand(opts.ProjectKey, commitSHA, branch, startedAt, evidencedto.MergeFindings(collected.Evidences), collected.Reported(), cmdOpts...)
	if err != nil {
		return sendtoserver.Command{}, fmt.Errorf("build submission: %w", err)
	}
	return cmd, nil
}

func failedForWhatIsNew(ruling sendtoserver.Ruling) bool {
	if ruling.FailedForWhatIsNew != nil {
		return *ruling.FailedForWhatIsNew
	}
	return !ruling.Passed && countsWhatIsNew(ruling.Subtype)
}

func countsWhatIsNew(subtype string) bool {
	known, err := evidence.NewSubtype(subtype)
	return err == nil && known.CountsWhatIsNew()
}

type answerOfTheServer interface {
	Status() int
	Reason() string
}

func refusalOfOneProject(err error) (status int, reason string, refused bool) {
	var answer answerOfTheServer
	if !errors.As(err, &answer) {
		return 0, "", false
	}
	status = answer.Status()
	if status < http.StatusBadRequest || status >= http.StatusInternalServerError || status == http.StatusUnauthorized {
		return 0, "", false
	}
	reason = answer.Reason()
	if reason == "" {
		reason = err.Error()
	}
	return status, reason, true
}

func refusedToGive(what string, err error) (string, bool) {
	status, reason, refused := refusalOfOneProject(err)
	if !refused {
		return "", false
	}
	return fmt.Sprintf("the server refused to give the %s of the project (status %d): %s", what, status, reason), true
}

func whyNotFiled(failure error) string {
	var refused answerOfTheServer
	if errors.As(failure, &refused) {
		return fmt.Sprintf("the server refused it (status %d): %s", refused.Status(), refused.Reason())
	}
	return strings.TrimPrefix(failure.Error(), "file pleading: ")
}
