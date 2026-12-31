package judgeworkspace

import (
	"context"
	"errors"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/declaredworkspace"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
)

func (h *Handler) judgeProject(ctx context.Context, current *run, project declaredworkspace.Project, progress Progress) (ProjectResult, error) {
	cmd := current.command
	options := collectOptionsOf(project)
	scopedRun := false
	if current.targetFile != "" {
		files := targetFiles{Files: h.deps.Files, Resolver: h.deps.TargetResolver, Log: h.deps.Log}
		scoped, err := files.Narrow(ctx, cmd.workspace, project, current.targetFile)
		if err != nil {
			return ProjectResult{}, err
		}
		options = append([]collectevidence.CommandOption{collectevidence.WithScopedTargets(scoped)}, options...)
		scopedRun = true
		if storesVerdict(cmd.findingsOnly, cmd.dryRun) {
			if err := h.forget(ctx, cmd.workspace, []string{project.Name}); err != nil {
				return ProjectResult{}, err
			}
		}
	}

	if refusal, refused := current.refused[project.Name]; refused {
		return ProjectResult{}, NotJudgedError{Project: project.Name, Reason: refusal}
	}

	compared := branchToCompareWith(current.comparedBranches[project.Name], project.DefaultBranch)
	collectCmd, err := collectevidence.NewCommand(cmd.workspace, project.TargetPattern, project.Name, compared, project.Languages, cmd.findingsOnly, options...)
	if err != nil {
		return ProjectResult{}, asItIs(err)
	}

	finished := progress.Working(StepCollectingEvidence)
	collected, err := h.deps.Collect.Execute(ctx, collectCmd)
	finished()
	if err != nil {
		if ctx.Err() != nil || stopsTheWorkspace(err) {
			return ProjectResult{}, asItIs(err)
		}
		return ProjectResult{}, NotJudgedError{Project: project.Name, Reason: whyItStopped(err), Cause: err}
	}
	if len(collected.Evidences) == 0 && collected.Tests == collectevidence.TestsNotRun {
		if current.targetFile != "" {
			return ProjectResult{}, NobodyAnalysesFileError{File: current.targetFile, Projects: []string{project.Name}}
		}
		if cmd.findingsOnly {
			return ProjectResult{}, ProjectSkippedError{Project: project.Name, Reason: noToolsToLint}
		}
		return ProjectResult{}, NotJudgedError{Project: project.Name, Reason: nothingToJudge}
	}
	if len(collected.Evidences) == 0 {
		collected.Evidences = []evidencedto.Evidence{testsRanEvidence()}
	}
	if collected.BuildWarning != "" {
		h.deps.Log.WarnContext(ctx, "bazel build had partial failures", "detail", collected.BuildWarning)
	}

	if !cmd.absolute && !scopedRun && project.TargetPattern != "" {
		unseen := leftOut{Baselines: h.deps.Baselines, Files: h.deps.Files, Resolver: h.deps.TargetResolver, Log: h.deps.Log}
		collected.NotLookedAt = unseen.Find(ctx, lookingFor{
			Workspace:     cmd.workspace,
			TenantID:      current.view.TenantID,
			ProjectID:     project.ID,
			Branch:        compared,
			TargetPattern: project.TargetPattern,
			Excludes:      project.ExcludePatterns,
		}, collected)
	}

	deps := runDeps{Log: h.deps.Log, Notices: progress, Submit: h.deps.Submit, Server: current.sendToServer}
	opts := runOptions{
		ProjectKey:       project.Key,
		ComparedBranch:   compared,
		Quick:            cmd.findingsOnly,
		Absolute:         cmd.absolute,
		NoBaselineUpdate: cmd.withoutBaselineUpdate,
		PartOfTheProject: scopedRun,
		PRNumber:         cmd.pullRequest.Number,
		PRTitle:          cmd.pullRequest.Title,
		PRAuthor:         cmd.pullRequest.Author,
		PRBranch:         cmd.pullRequest.Branch,
		PRTarget:         cmd.pullRequest.Target,
		TargetPattern:    project.TargetPattern,
		ExcludePatterns:  project.ExcludePatterns,
		Workspace:        cmd.workspace,
		ServerURL:        current.view.ServerURL,
		DefaultBranch:    project.DefaultBranch,
		Gate:             gateOf(project),

		UncommittedChanges: current.uncommitted,
	}
	finished = progress.Working(StepEvaluatingGate)
	result, err := runProject(ctx, deps, cmd.workspace, collected, current.view.TenantID, project.ID, project.Name, current.commit, current.branch, current.startedAt, opts)
	finished()
	var unjudged ServerCouldNotJudgeError
	if errors.As(err, &unjudged) && ctx.Err() == nil {
		return ProjectResult{}, NotJudgedError{Project: project.Name, Reason: unjudged.Error(), Cause: err}
	}
	return result, err
}

func testsRanEvidence() evidencedto.Evidence {
	return evidencedto.Evidence{
		Subtype:       evidence.SubtypeToolExecution.String(),
		Source:        "bazel",
		CollectedAt:   time.Now().UTC(),
		ToolExecution: &evidencedto.ToolExecution{},
	}
}

func collectOptionsOf(project declaredworkspace.Project) []collectevidence.CommandOption {
	var options []collectevidence.CommandOption
	if len(project.ExcludePatterns) > 0 {
		options = append(options, collectevidence.WithExcludePatterns(project.ExcludePatterns))
	}
	if len(project.ToolSelection) > 0 {
		options = append(options, collectevidence.WithToolSelection(project.ToolSelection))
	}
	if len(project.BazelConfigs) > 0 {
		options = append(options, collectevidence.WithBazelConfigs(project.BazelConfigs))
	}
	options = append(options, collectevidence.WithCoverageOptions(collectevidence.CoverageOptions{
		TestSizeFilters:       project.CoverageOptions.TestSizeFilters,
		TestTagFilters:        project.CoverageOptions.TestTagFilters,
		InstrumentationFilter: project.CoverageOptions.InstrumentationFilter,
	}))
	options = append(options, collectevidence.WithDetectCycles(project.DetectsCycles))
	if bridges := bridgeSpecs(project); len(bridges) > 0 {
		options = append(options, collectevidence.WithBridges(bridges))
	}
	return options
}

func bridgeSpecs(project declaredworkspace.Project) []collectevidence.BridgeSpec {
	specs := make([]collectevidence.BridgeSpec, 0, len(project.Bridges))
	for _, bridge := range project.Bridges {
		specs = append(specs, collectevidence.BridgeSpec{
			Name:        bridge.Name,
			Aspect:      bridge.Aspect,
			SARIFSuffix: bridge.SARIFSuffix,
			BuildFlags:  bridge.BuildFlags,
		})
	}
	return specs
}

func gateOf(project declaredworkspace.Project) sendtoserver.Gate {
	rules := make([]sendtoserver.GateRule, 0, len(project.GateRules))
	for _, rule := range project.GateRules {
		rules = append(rules, sendtoserver.GateRule{
			Subtype:     rule.Subtype,
			Strategy:    rule.Strategy,
			Thresholds:  rule.Thresholds,
			Forbidden:   rule.Forbidden,
			MinResolved: rule.MinResolved,
			MinDelta:    rule.MinDelta,
		})
	}
	return sendtoserver.Gate{Rules: rules}
}

func stopsTheWorkspace(err error) bool {
	var failure interface{ OfTheWorkspace() bool }
	return errors.As(err, &failure) && failure.OfTheWorkspace()
}

func whyItStopped(err error) string {
	var explained interface {
		error
		Detail() string
	}
	if errors.As(err, &explained) {
		return explained.Error()
	}
	return err.Error()
}
