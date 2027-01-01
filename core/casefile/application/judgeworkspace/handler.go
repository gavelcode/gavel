package judgeworkspace

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/declaredworkspace"
	"github.com/usegavel/gavel/core/casefile/application/preparebaseline"
	"github.com/usegavel/gavel/core/casefile/application/preparegate"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	"github.com/usegavel/gavel/core/casefile/application/storedverdicts"
	"github.com/usegavel/gavel/core/casefile/application/submit"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
)

var ErrStructureInvalid = errors.New("the structure of the workspace is invalid")

type Dependencies struct {
	Submit         *submit.Handler
	Collect        *collectevidence.Handler
	Registrar      declaredworkspace.Registrar
	Baselines      preparebaseline.BaselineRepository
	SourceContext  SourceContext
	Verifier       StructureVerifier
	Files          WorkspaceFiles
	TargetResolver TargetResolver
	Connector      ServerConnector
	Sources        sendtoserver.SourceReader
	ProjectGates   preparegate.ProjectGates
	Verdicts       storedverdicts.Verdicts
	Log            *slog.Logger
}

type Handler struct {
	deps Dependencies
}

func NewHandler(deps Dependencies) *Handler {
	required := map[string]bool{
		"Submit":         deps.Submit != nil,
		"Collect":        deps.Collect != nil,
		"Registrar":      deps.Registrar != nil,
		"Baselines":      deps.Baselines != nil,
		"SourceContext":  deps.SourceContext != nil,
		"Verifier":       deps.Verifier != nil,
		"Files":          deps.Files != nil,
		"TargetResolver": deps.TargetResolver != nil,
		"Connector":      deps.Connector != nil,
		"Sources":        deps.Sources != nil,
		"ProjectGates":   deps.ProjectGates != nil,
		"Verdicts":       deps.Verdicts != nil,
	}
	for name, given := range required {
		if !given {
			panic("judgeworkspace: " + name + " must not be nil")
		}
	}
	if deps.Log == nil {
		deps.Log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return &Handler{deps: deps}
}

type run struct {
	command          Command
	view             declaredworkspace.Workspace
	preparation      preparation
	sendToServer     *sendtoserver.Handler
	commit           string
	branch           string
	missingBranch    MissingBranch
	targetFile       string
	comparedBranches map[string]string
	startedAt        time.Time
	drafts           gateSources
	refused          map[string]string
	uncommitted      []string
}

func (current *run) options() runOptions {
	opts := current.command.options()
	opts.UncommittedChanges = current.uncommitted
	return opts
}

func (h *Handler) Execute(ctx context.Context, cmd Command, progress Progress) (Result, error) {
	marks, err := h.leaveMarks(ctx, cmd)
	if err != nil {
		return Result{}, err
	}
	current := &run{command: cmd, targetFile: cmd.targetFile}
	if err := h.begin(ctx, current, progress); err != nil {
		return Result{}, err
	}
	if err := h.prepare(ctx, current, progress); err != nil {
		return Result{}, err
	}

	current.startedAt = time.Now().UTC()
	results, skipped, err := h.judgeProjects(ctx, current, progress)
	if err != nil {
		return Result{}, err
	}
	markWhereTheGateCameFrom(results, current.drafts, declaredGateRules(current.view.Projects), current.view.ServerURL)
	for index := range results {
		results[index].TargetFile = current.targetFile
		results[index].UncommittedChanges = current.uncommitted
	}
	current.preparation.DeclareGavelspace(ctx, current.view, results)

	outcome := Result{Projects: results, Skipped: skipped, StartedAt: current.startedAt}
	if err := progress.Judged(outcome); err != nil {
		return Result{}, asItIs(err)
	}
	if storesVerdict(cmd.findingsOnly, cmd.dryRun) {
		if err := h.deps.Verdicts.Save(ctx, cmd.workspace, storedOf(results)); err != nil {
			return Result{}, fmt.Errorf("write results cache: %w", err)
		}
		if cmd.targetFile == "" {
			if err := h.finish(ctx, cmd, marks, current.view.Projects); err != nil {
				return Result{}, err
			}
		}
	}
	return outcome, nil
}

func (h *Handler) LeaveUnfinished(ctx context.Context, workspace string, opts ...CommandOption) error {
	command := Command{workspace: workspace}
	for _, opt := range opts {
		opt(&command)
	}
	_, err := h.leaveMarks(ctx, command)
	return err
}

func (h *Handler) leaveMarks(ctx context.Context, cmd Command) ([]storedverdicts.Unfinished, error) {
	if !storesVerdict(cmd.findingsOnly, cmd.dryRun) || cmd.targetFile != "" {
		return nil, nil
	}
	started := time.Now().UTC()
	full := cmd.project == ""
	var declared []string
	err := errors.New("what the run was asked to judge is not known")
	if !cmd.unreadable {
		declared, err = h.deps.Registrar.Declared(ctx, declaredworkspace.Request{Workspace: cmd.workspace, ConfigPath: cmd.config})
	}
	var judged []string
	switch {
	case err != nil, !full && !slices.Contains(declared, cmd.project):
	case full:
		judged = declared
	default:
		judged = []string{cmd.project}
	}
	marks := make([]storedverdicts.Unfinished, 0, len(judged)+1)
	for _, name := range judged {
		marks = append(marks, storedverdicts.Unfinished{Project: name, StartedAt: started})
	}
	if len(judged) == 0 && (err != nil || !full) {
		marks = append(marks, storedverdicts.Unfinished{Full: full, StartedAt: started})
	}
	if err := h.deps.Verdicts.Leave(ctx, cmd.workspace, marks); err != nil {
		return nil, fmt.Errorf("mark the run as not finished: %w", err)
	}
	if len(judged) > 0 {
		if err := h.forget(ctx, cmd.workspace, judged); err != nil {
			return nil, err
		}
	}
	return marks, nil
}

func (h *Handler) finish(ctx context.Context, cmd Command, marks []storedverdicts.Unfinished, projects []declaredworkspace.Project) error {
	finished := append([]storedverdicts.Unfinished{{}}, marks...)
	if cmd.project == "" {
		finished = append(finished, storedverdicts.Unfinished{Full: true})
		left, err := h.deps.Verdicts.Unfinished(ctx, cmd.workspace)
		if err != nil {
			return fmt.Errorf("look for runs that did not finish: %w", err)
		}
		for _, run := range left {
			if !run.NotKnown() && !slices.ContainsFunc(projects, func(project declaredworkspace.Project) bool { return project.Name == run.Project }) {
				finished = append(finished, run)
			}
		}
	}
	if err := h.deps.Verdicts.Finish(ctx, cmd.workspace, finished); err != nil {
		return fmt.Errorf("take away the mark of the run: %w", err)
	}
	return nil
}

func (h *Handler) forget(ctx context.Context, workspace string, names []string) error {
	if err := h.deps.Verdicts.Forget(ctx, workspace, names); err != nil {
		return fmt.Errorf("forget the earlier verdicts: %w", err)
	}
	return nil
}

func storedOf(results []ProjectResult) []storedverdicts.Verdict {
	stored := make([]storedverdicts.Verdict, 0, len(results))
	for _, result := range results {
		stored = append(stored, result.Stored())
	}
	return stored
}

func (h *Handler) begin(ctx context.Context, current *run, progress Progress) error {
	cmd := current.command
	issues, err := h.deps.Verifier.VerifyStructure(cmd.workspace)
	if err != nil {
		return asItIs(err)
	}
	if len(issues) > 0 {
		for _, issue := range issues {
			if err := progress.StructureIssue(issue); err != nil {
				return asItIs(err)
			}
		}
		return ErrStructureInvalid
	}

	view, err := h.deps.Registrar.Register(ctx, declaredworkspace.Request{
		Workspace:     cmd.workspace,
		ConfigPath:    cmd.config,
		Project:       cmd.project,
		ServerAddress: cmd.serverAddress,
		ServerToken:   cmd.serverToken,
	})
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	h.deps.Log.DebugContext(ctx, "loaded projects", "count", len(view.Projects))
	current.view = view

	toolingIssues, err := h.deps.Verifier.VerifyTooling(cmd.workspace, selectionOf(view.Projects))
	if err != nil {
		return asItIs(err)
	}
	if len(toolingIssues) > 0 {
		for _, issue := range toolingIssues {
			if err := progress.StructureIssue(issue); err != nil {
				return asItIs(err)
			}
		}
		return ErrStructureInvalid
	}

	if current.targetFile != "" {
		files := targetFiles{Files: h.deps.Files, Resolver: h.deps.TargetResolver, Log: h.deps.Log}
		current.targetFile, err = files.InWorkspace(cmd.workspace, current.targetFile)
		if err != nil {
			return err
		}
	}
	return nil
}

func (h *Handler) prepare(ctx context.Context, current *run, progress Progress) error {
	cmd := current.command
	view := current.view
	var server RemoteServer
	if view.ServerURL != "" {
		connected, err := h.deps.Connector(view.ServerURL, view.ServerToken, view.Gavelspace)
		if err != nil {
			return err
		}
		server = connected
		current.sendToServer = sendtoserver.NewHandler(server, h.deps.Sources, sendtoserver.WithLogger(h.deps.Log))
		h.deps.Log.DebugContext(ctx, "server mode enabled", "url", view.ServerURL)
	}

	commit, branch, err := h.gitInfo(ctx, cmd)
	if err != nil {
		return err
	}
	current.commit = commit
	current.branch = branch
	if storesVerdict(cmd.findingsOnly, cmd.dryRun) && cmd.targetFile == "" {
		changes := uncommittedChanges{Source: h.deps.SourceContext, Resolver: h.deps.TargetResolver, Log: h.deps.Log}
		current.uncommitted, err = changes.Find(ctx, cmd.workspace, view.Projects, cmd.commit != "" && cmd.branch != "")
		if err != nil {
			return asItIs(err)
		}
	}
	sent := current.options().ServerJudges(server != nil)
	if checkoutHasNoBranch(cmd.branch, branch) {
		current.missingBranch = BranchMissingJudgedHere
		if sent {
			current.missingBranch = BranchMissingSent
			if cmd.pullRequest.Number > 0 && pullRequestNotFiled(runOptions{Quick: cmd.findingsOnly, NoBaselineUpdate: cmd.withoutBaselineUpdate, PRNumber: cmd.pullRequest.Number, PRBranch: cmd.pullRequest.Branch}, true, branch) == "" {
				current.missingBranch = BranchMissingSentWithPullRequest
			}
		}
		if err := progress.CheckoutWithoutBranch(current.missingBranch); err != nil {
			return asItIs(err)
		}
	}

	current.preparation = preparation{Baselines: h.deps.Baselines, Gates: h.deps.ProjectGates, Server: server, Log: h.deps.Log}
	current.drafts, err = current.preparation.PrepareGates(ctx, view, sent)
	if err != nil {
		return err
	}
	current.refused = make(map[string]string)
	var asked []declaredworkspace.Project
	for _, project := range view.Projects {
		if refusal := current.drafts[project.Name].Refused; refusal != "" {
			current.refused[project.Name] = refusal
			continue
		}
		asked = append(asked, project)
	}
	prepared := preparebaseline.Result{}
	if len(asked) > 0 {
		prepared, err = current.preparation.PrepareBaselines(ctx, view.TenantID, asked, view.ServerURL, cmd.absolute)
		if err != nil {
			return err
		}
	}
	current.comparedBranches = make(map[string]string, len(prepared.Baselines))
	var readable []preparebaseline.ProjectBaseline
	for _, baseline := range prepared.Baselines {
		if baseline.Refused != "" {
			current.refused[baseline.ProjectName] = baseline.Refused
			continue
		}
		current.comparedBranches[baseline.ProjectName] = baseline.Branch
		readable = append(readable, baseline)
	}
	prepared.Baselines = readable
	if err := progress.BaselinesPrepared(preparedBaselinesOf(prepared)); err != nil {
		return asItIs(err)
	}
	if err := progress.Started(); err != nil {
		return asItIs(err)
	}
	return nil
}

func (h *Handler) gitInfo(ctx context.Context, cmd Command) (string, string, error) {
	commit := cmd.commit
	if commit == "" {
		sha, err := h.deps.SourceContext.CommitSHA(ctx, cmd.workspace)
		if err != nil {
			return "", "", asItIs(err)
		}
		commit = sha
	}
	branch := cmd.branch
	if branch == "" {
		name, err := h.deps.SourceContext.Branch(ctx, cmd.workspace)
		if err != nil {
			return "", "", asItIs(err)
		}
		branch = name
	}
	h.deps.Log.DebugContext(ctx, "resolved git info", "commit", commit, "branch", branch)
	return commit, branch, nil
}

func setAside(err error, project string, progress Progress, excludedBy, nobodyLooks *[]string, skippedProjects *[]SkippedProject) error {
	if errors.Is(err, errProjectOutOfScope) {
		return nil
	}
	if errors.Is(err, ErrTargetFileExcluded) {
		*excludedBy = append(*excludedBy, project)
		return nil
	}
	var skipped ProjectSkippedError
	if errors.As(err, &skipped) {
		*skippedProjects = append(*skippedProjects, SkippedProject{Name: skipped.Project, Reason: skipped.Reason})
		if told := progress.ProjectSkipped(skipped.Project, skipped.Reason); told != nil {
			return asItIs(told)
		}
		return nil
	}
	var nobody NobodyAnalysesFileError
	if errors.As(err, &nobody) {
		*nobodyLooks = append(*nobodyLooks, nobody.Projects...)
		return nil
	}
	var unbuilt NoTargetBuildsFileError
	if errors.As(err, &unbuilt) {
		return unbuilt
	}
	return fmt.Errorf("project %s: %w", project, err)
}

func (h *Handler) judgeProjects(ctx context.Context, current *run, progress Progress) ([]ProjectResult, []SkippedProject, error) {
	projects := current.view.Projects
	results := make([]ProjectResult, 0, len(projects))
	var excludedBy, nobodyLooks []string
	var skippedProjects []SkippedProject
	for position, project := range projects {
		if err := progress.ProjectStarted(project.Name, position+1, len(projects)); err != nil {
			return nil, nil, asItIs(err)
		}
		result, err := h.judgeOrNotJudged(ctx, current, project, progress)
		if err != nil {
			if fatal := setAside(err, project.Name, progress, &excludedBy, &nobodyLooks, &skippedProjects); fatal != nil {
				return nil, nil, fatal
			}
			continue
		}
		results = append(results, result)
	}
	if current.targetFile != "" && len(results) == 0 {
		if len(nobodyLooks) > 0 {
			return nil, nil, NobodyAnalysesFileError{File: current.targetFile, Projects: nobodyLooks}
		}
		if len(excludedBy) > 0 {
			return nil, nil, fmt.Errorf("%w: %s is excluded by project %s", ErrTargetFileExcluded, current.targetFile, strings.Join(excludedBy, ", "))
		}
		return nil, nil, fmt.Errorf("%w: %s", ErrNoProjectCoversTargetFile, current.targetFile)
	}
	return results, skippedProjects, nil
}

func preparedBaselinesOf(prepared preparebaseline.Result) []PreparedBaseline {
	baselines := make([]PreparedBaseline, 0, len(prepared.Baselines))
	for _, baseline := range prepared.Baselines {
		baselines = append(baselines, PreparedBaseline{
			Project:             baseline.ProjectName,
			Source:              baseline.Source,
			HasPrevious:         baseline.HasPrevious,
			Fingerprints:        baseline.FingerprintCount,
			FingerprintsKnown:   baseline.FindingsKnown,
			ArchViolations:      len(baseline.ArchIDs),
			ArchViolationsKnown: baseline.ViolationsKnown,
		})
	}
	return baselines
}

func selectionOf(projects []declaredworkspace.Project) map[string][]string {
	selection := make(map[string][]string)
	for _, project := range projects {
		for language, tools := range project.ToolSelection {
			for _, tool := range tools {
				if !slices.Contains(selection[language], tool) {
					selection[language] = append(selection[language], tool)
				}
			}
		}
	}
	return selection
}

func notJudgedResult(current *run, name, reason string) ProjectResult {
	return current.withoutInventedBranch(ProjectResult{Name: name, Verdict: verdict.OutcomeFail.String(), NotJudged: reason, CommitSHA: current.commit, Branch: current.branch, StartedAt: current.startedAt})
}

func (current *run) withoutInventedBranch(result ProjectResult) ProjectResult {
	if !current.missingBranch.Missing() {
		return result
	}
	result.Branch = ""
	result.MissingBranch = current.missingBranch
	return result
}

func (h *Handler) judgeOrNotJudged(ctx context.Context, current *run, project declaredworkspace.Project, progress Progress) (ProjectResult, error) {
	result, err := h.judgeProject(ctx, current, project, progress)
	var notJudged NotJudgedError
	if !errors.As(err, &notJudged) {
		return current.withoutInventedBranch(result), err
	}
	var detailed interface{ Detail() string }
	if errors.As(err, &detailed) {
		h.deps.Log.DebugContext(ctx, "project not judged", "project", project.Name, "detail", detailed.Detail())
	}
	return notJudgedResult(current, project.Name, notJudged.Reason), nil
}
