package judge

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/declaredworkspace"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	"github.com/usegavel/gavel/core/casefile/application/preparebaseline"
	"github.com/usegavel/gavel/core/casefile/application/preparegate"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	"github.com/usegavel/gavel/core/casefile/application/storedverdicts"
	"github.com/usegavel/gavel/core/casefile/application/submit"
	"github.com/usegavel/gavel/core/casefile/application/targetscope"
	outputjson "github.com/usegavel/gavel/core/casefile/userinterface/cli/judge/output/json"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/judge/output/render"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/judge/output/sarif"
	"github.com/usegavel/gavel/core/platform/userinterface/cli/ui"
)

var ErrVerdictFail = errors.New("one or more projects failed the quality gate")

var (
	errProjectOutOfScope    = errors.New("project outside target-file scope")
	errTargetFileExcluded   = errors.New("target file excluded by project")
	errTargetFileNotCovered = errors.New("no project covers the target file")
)

type RunOptions struct {
	Options
	Quick      bool
	TargetFile string
}

type Runner struct {
	deps deps
}

func NewRunner(
	submitHandler *submit.Handler,
	collectEvHandler *collectevidence.Handler,
	registrar declaredworkspace.Registrar,
	baselines preparebaseline.BaselineRepository,
	resolveWorkspace WorkspaceResolver,
	source SourceContext,
	verifier StructureVerifier,
	logger *slog.Logger,
	targetResolver TargetResolver,
	connect ServerConnector,
	sources sendtoserver.SourceReader,
	projectGates preparegate.ProjectGates,
	verdicts storedverdicts.Verdicts,
) Runner {
	if registrar == nil {
		panic("judge: Registrar must not be nil")
	}
	if resolveWorkspace == nil {
		panic("judge: WorkspaceResolver must not be nil")
	}
	if verifier == nil {
		panic("judge: StructureVerifier must not be nil")
	}
	if connect == nil {
		panic("judge: ServerConnector must not be nil")
	}
	if sources == nil {
		panic("judge: SourceReader must not be nil")
	}
	if projectGates == nil {
		panic("judge: ProjectGates must not be nil")
	}
	if verdicts == nil {
		panic("judge: Verdicts must not be nil")
	}
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}

	return Runner{deps: deps{
		submitH:          submitHandler,
		collectEvH:       collectEvHandler,
		registrar:        registrar,
		baselines:        baselines,
		resolveWorkspace: resolveWorkspace,
		source:           source,
		validate:         verifier,
		log:              logger,
		targetResolver:   targetResolver,
		connect:          connect,
		sources:          sources,
		projectGates:     projectGates,
		verdicts:         verdicts,
	}}
}

func (r Runner) Run(cmd *cobra.Command, opts RunOptions) error {
	return run(cmd, opts, r.deps)
}

func NewCommand(runner Runner) *cobra.Command {
	opts := Options{}

	cmd := &cobra.Command{
		Use:   "judge",
		Short: "Run analyzers and evaluate quality gate",
		Long: `Run static analyzers as Bazel aspects, collect coverage, check architecture
constraints, and evaluate the quality gate for each project defined in gavel.yaml.

The pipeline for each project:
  1. Run lint aspects (per-language: golangci-lint, PMD, SpotBugs, etc.)
  2. Collect coverage via bazel coverage
  3. Check architecture constraints via archtest aspects
  4. Submit evidence, evaluate quality gate, render verdict

By default, the quality gate evaluates only NEW findings (compared against the
baseline in .gavel/baseline/). Use --absolute to evaluate all findings regardless.
Use --project to analyze a single project, or gavel lint for a findings-only run.

Exit code 0 means all projects passed. Exit code 1 means one or more failed.`,
		Example: `  gavel judge
  gavel judge --project=payments
  gavel judge --absolute
  gavel judge --json
  gavel judge --timeout=10m
  gavel judge --output-sarif report.sarif`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runner.Run(cmd, RunOptions{Options: opts})
		},
	}
	RegisterFlags(cmd, &opts)
	return cmd
}

const detachedHead = "HEAD"

func storesVerdict(opts RunOptions) bool {
	return !opts.Quick
}

func run(cmd *cobra.Command, opts RunOptions, deps deps) error {
	ctx, cancel := context.WithTimeout(cmd.Context(), opts.Timeout)
	defer cancel()
	writer := cmd.OutOrStdout()

	workspace, view, err := setupWorkspace(ctx, writer, opts.Options, deps)
	if err != nil {
		return err
	}
	if opts.TargetFile != "" {
		opts.TargetFile, err = targetFileInWorkspace(workspace, opts.TargetFile)
		if err != nil {
			return err
		}
	}

	opts.ServerURL = view.ServerURL
	if opts.ServerURL != "" {
		server, scErr := deps.connect(opts.ServerURL, view.ServerToken, view.Gavelspace)
		if scErr != nil {
			return scErr
		}
		deps.server = server
		deps.sendToServer = sendtoserver.NewHandler(server, deps.sources, sendtoserver.WithLogger(deps.log))
		deps.log.Debug("server mode enabled", "url", opts.ServerURL)
	} else if opts.PRNumber > 0 {
		deps.log.WarnContext(ctx, "--pr-number only files the pull request on a server: pass --server (or declare one) to keep it; this run files nothing")
	}

	commitSHA, branch, err := resolveGitInfo(ctx, deps.source, opts.CommitSHA, opts.Branch)
	if err != nil {
		return err
	}
	deps.log.Debug("resolved git info", "commit", commitSHA, "branch", branch)
	sent := judgeworkspace.Options{Quick: opts.Quick, NoBaselineUpdate: opts.NoBaselineUpdate}.ServerJudges(deps.server != nil)
	if err := warnDetachedBranch(cmd.ErrOrStderr(), sent, opts.Branch, branch); err != nil {
		return err
	}

	draftGates, err := prepareGates(ctx, deps, view, sent)
	if err != nil {
		return err
	}

	comparedBranches := map[string]string{}
	var onlyTheBranch []preparebaseline.HandlerOption
	if opts.Absolute {
		onlyTheBranch = append(onlyTheBranch, preparebaseline.WithOnlyTheComparedBranch())
	}
	blResult, err := prepareBaselines(ctx, deps, view.TenantID, view.Projects, opts.ServerURL, onlyTheBranch...)
	if err != nil {
		return err
	}
	for _, prepared := range blResult.Baselines {
		comparedBranches[prepared.ProjectName] = prepared.Branch
	}
	if !opts.JSONOutput && !opts.Absolute {
		if err := printBaselineStatus(writer, blResult); err != nil {
			return err
		}
	}
	if !opts.JSONOutput {
		if _, err := fmt.Fprint(writer, ui.Header("JUDGE")); err != nil {
			return err
		}
	}

	startedAt := time.Now().UTC()
	results, err := executeProjects(ctx, writer, deps, workspace, view.TenantID, view.Projects, comparedBranches, commitSHA, branch, startedAt, opts)
	if err != nil {
		return err
	}

	markWhereTheGateCameFrom(results, draftGates, opts.ServerURL)
	for index := range results {
		results[index].TargetFile = opts.TargetFile
	}

	declareGavelspace(ctx, deps, view, results)

	if err := emitResults(writer, results, opts.Options, startedAt); err != nil {
		return err
	}
	if opts.JSONOutput {
		if err := warnGateAdopted(cmd.ErrOrStderr(), results); err != nil {
			return err
		}
	}
	if storesVerdict(opts) {
		if err := deps.verdicts.Save(ctx, workspace, storedOf(results)); err != nil {
			return fmt.Errorf("write results cache: %w", err)
		}
	}
	if err := emitSARIF(writer, results, opts.Options); err != nil {
		return err
	}
	if err := emitLCOV(writer, results, opts.Options); err != nil {
		return err
	}

	if !opts.JSONOutput && len(results) > 1 {
		summaries := make([]render.ProjectSummary, 0, len(results))
		for _, projResult := range results {
			summaries = append(summaries, render.ProjectSummary{
				Name:        projResult.Name,
				Verdict:     projResult.Verdict,
				Findings:    projResult.FindingsCount,
				NewFindings: projResult.Delta.NewCount,
				Coverage:    projResult.CoveragePercent,
				Violations:  projResult.ViolationsCount,

				CoverageDisplay: coverageDisplay(projResult),
			})
		}
		if _, err := fmt.Fprint(writer, render.SummaryTable(summaries, time.Since(startedAt))); err != nil {
			return err
		}
	}

	if hasUnapprovedVerdict(results) {
		return ErrVerdictFail
	}
	return nil
}

func storedOf(results []judgeworkspace.Result) []storedverdicts.Verdict {
	stored := make([]storedverdicts.Verdict, 0, len(results))
	for _, result := range results {
		stored = append(stored, result.Stored())
	}
	return stored
}

func setupWorkspace(ctx context.Context, writer io.Writer, opts Options, deps deps) (string, declaredworkspace.Workspace, error) {
	workspace, err := deps.resolveWorkspace()
	if err != nil {
		return "", declaredworkspace.Workspace{}, err
	}
	deps.log.Debug("resolved workspace", "path", workspace)

	if err := validateStructure(writer, deps.validate, workspace); err != nil {
		return "", declaredworkspace.Workspace{}, err
	}

	view, err := deps.registrar.Register(ctx, declaredworkspace.Request{
		Workspace:     workspace,
		ConfigPath:    opts.Config,
		Project:       opts.Project,
		ServerAddress: opts.ServerURL,
		ServerToken:   opts.ServerToken,
	})
	if err != nil {
		return "", declaredworkspace.Workspace{}, fmt.Errorf("load config: %w", err)
	}

	deps.log.Debug("loaded projects", "count", len(view.Projects))
	return workspace, view, nil
}

func executeProjects(
	ctx context.Context,
	writer io.Writer,
	deps deps,
	workspace string,
	tenantID string,
	projects []declaredworkspace.Project,
	comparedBranches map[string]string,
	commitSHA, branch string,
	startedAt time.Time,
	opts RunOptions,
) ([]judgeworkspace.Result, error) {
	interactive := !opts.JSONOutput && ui.IsTerminal(writer)
	results := make([]judgeworkspace.Result, 0, len(projects))
	var excludedBy []string
	for i, project := range projects {
		if !opts.JSONOutput {
			if _, err := fmt.Fprintf(writer, "\n  %s %s (%d/%d)\n", ui.GoldBar.Render("▸"), project.Name, i+1, len(projects)); err != nil {
				return nil, err
			}
		}
		projResult, err := runProject(ctx, writer, deps, workspace, tenantID, project, comparedBranches[project.Name], commitSHA, branch, startedAt, opts, interactive)
		if err != nil {
			if errors.Is(err, errProjectOutOfScope) {
				continue
			}
			if errors.Is(err, errTargetFileExcluded) {
				excludedBy = append(excludedBy, project.Name)
				continue
			}
			var unbuilt noTargetBuildsFileError
			if errors.As(err, &unbuilt) {
				return nil, unbuilt
			}
			return nil, fmt.Errorf("project %s: %w", project.Name, err)
		}
		results = append(results, projResult)
	}
	if opts.TargetFile != "" && deps.targetResolver != nil && len(results) == 0 {
		if len(excludedBy) > 0 {
			return nil, fmt.Errorf("%w: %s is excluded by project %s", errTargetFileExcluded, opts.TargetFile, strings.Join(excludedBy, ", "))
		}
		return nil, fmt.Errorf("%w: %s", errTargetFileNotCovered, opts.TargetFile)
	}
	return results, nil
}

func warnDetachedBranch(stderr io.Writer, sent bool, requested, resolved string) error {
	if !sent || requested != "" || resolved != detachedHead {
		return nil
	}
	if _, err := fmt.Fprintln(stderr, "warning: the checkout has no branch, so the run counts for the pull request but not for the state nor the baseline of a branch; pass --branch"); err != nil {
		return fmt.Errorf("write warning: %w", err)
	}
	return nil
}

func warnGateAdopted(stderr io.Writer, results []judgeworkspace.Result) error {
	for _, projResult := range results {
		if !projResult.GateAdopted {
			continue
		}
		if _, err := fmt.Fprintln(stderr, "warning: "+render.GateAdoptedText(projResult.Name)); err != nil {
			return fmt.Errorf("write warning: %w", err)
		}
	}
	return nil
}

func emitResults(writer io.Writer, results []judgeworkspace.Result, opts Options, startedAt time.Time) error {
	if opts.JSONOutput {
		return outputjson.Write(writer, results)
	}
	elapsed := time.Since(startedAt)
	for _, projResult := range results {
		if !opts.Summary {
			if _, err := fmt.Fprint(writer, render.Findings(projResult)); err != nil {
				return err
			}
			if _, err := fmt.Fprint(writer, render.CoverageSummary(projResult)); err != nil {
				return err
			}
		}
		if _, err := fmt.Fprint(writer, render.JudgeVerdict(projResult.Verdict, projResult.Name, projResult.FindingsCount, projResult.ViolationsCount, projResult.CoveragePercent, coverageDisplay(projResult), elapsed)); err != nil {
			return err
		}
		if _, err := fmt.Fprint(writer, render.DeltaSummary(projResult.FindingsCount, projResult.Delta.FindingsDelta, projResult.CoveragePercent, projResult.Delta.CoverageDelta, projResult.Delta.NewCount, projResult.Delta.FixedCount, projResult.Delta.ExistingCount, projResult.Delta.HasPrevious, projResult.Delta.NewViolationsCount, projResult.Delta.FixedViolationsCount, projResult.Delta.ExistingViolationsCount, projResult.Delta.HasArchPrevious)); err != nil {
			return err
		}
		for i, rl := range projResult.Rulings {
			last := i == len(projResult.Rulings)-1
			if _, err := fmt.Fprint(writer, rulingLine(rl, last)); err != nil {
				return err
			}
		}
		if _, err := fmt.Fprint(writer, judgedLine(projResult)); err != nil {
			return err
		}
		if projResult.GateAdopted {
			if _, err := fmt.Fprint(writer, render.GateAdopted(projResult.Name)); err != nil {
				return err
			}
		}
		if projResult.FirstRun {
			if _, err := fmt.Fprint(writer, render.FirstRunHint()); err != nil {
				return err
			}
		}
		if projResult.BuildWarning != "" {
			if _, err := fmt.Fprint(writer, render.BuildWarning()); err != nil {
				return err
			}
		}
		if projResult.CoverageWarning != "" {
			if _, err := fmt.Fprint(writer, render.CoverageWarning(projResult.CoverageWarning)); err != nil {
				return err
			}
		}
		if unsaid := toolsNotYetSaid(projResult.UnanalyzedTools, projResult.ToolFailures); len(unsaid) > 0 {
			if _, err := fmt.Fprint(writer, render.MissingTargetsWarning(projResult.Name, unsaid)); err != nil {
				return err
			}
		}
	}
	return nil
}

func judgedLine(result judgeworkspace.Result) string {
	if result.JudgedBy == judgeworkspace.JudgedByServer {
		return render.JudgedByServer(result.ServerURL)
	}
	return render.JudgedWithGate(result.Name, result.GateFrom, result.ServerURL)
}

func toolsNotYetSaid(unanalyzed []string, failures []evidencedto.ToolFailure) []string {
	said := make(map[string]bool, len(failures))
	for _, failed := range failures {
		said[failed.Tool] = true
	}
	var unsaid []string
	for _, tool := range unanalyzed {
		if !said[tool] {
			unsaid = append(unsaid, tool)
		}
	}
	return unsaid
}

func coverageDisplay(result judgeworkspace.Result) render.CoverageDisplay {
	switch {
	case result.CoverageSkipped:
		return render.CoverageOmitted
	case result.NoCoverageData:
		return render.CoverageMissing
	}
	return render.CoverageShown
}

func emitSARIF(writer io.Writer, results []judgeworkspace.Result, opts Options) error {
	if opts.OutputSARIF == "" {
		return nil
	}
	docs := make([][]byte, 0)
	for _, r := range results {
		docs = append(docs, r.RawSARIFDocs...)
	}
	if err := sarif.Write(opts.OutputSARIF, docs); err != nil {
		return fmt.Errorf("write SARIF output: %w", err)
	}
	if !opts.JSONOutput {
		if _, err := fmt.Fprintf(writer, "\n  SARIF report written to %s\n", opts.OutputSARIF); err != nil {
			return err
		}
	}
	return nil
}

const (
	lcovDirPermission  = 0o755
	lcovFilePermission = 0o644
)

func emitLCOV(writer io.Writer, results []judgeworkspace.Result, opts Options) error {
	if opts.OutputLCOV == "" {
		return nil
	}
	var merged []byte
	for _, r := range results {
		if len(r.RawLCOV) == 0 {
			continue
		}
		merged = append(merged, r.RawLCOV...)
		if merged[len(merged)-1] != '\n' {
			merged = append(merged, '\n')
		}
	}
	if len(merged) == 0 {
		return nil
	}
	if err := writeLCOV(opts.OutputLCOV, merged); err != nil {
		return fmt.Errorf("write LCOV output: %w", err)
	}
	if !opts.JSONOutput {
		if _, err := fmt.Fprintf(writer, "\n  LCOV report written to %s\n", opts.OutputLCOV); err != nil {
			return err
		}
	}
	return nil
}

func writeLCOV(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), lcovDirPermission); err != nil {
		return fmt.Errorf("create lcov directory: %w", err)
	}
	return os.WriteFile(path, data, lcovFilePermission)
}

type noTargetBuildsFileError struct{ file string }

func (e noTargetBuildsFileError) Error() string {
	return fmt.Sprintf("no Bazel target builds %s: Gavel does not analyse it, and neither does CI. If it is code, add it to a target of its BUILD file and try again", e.file)
}

func narrowToTargetFile(ctx context.Context, deps deps, workspace string, project declaredworkspace.Project, targetFile string) ([]string, error) {
	ownerTarget, err := deps.targetResolver.FindOwnerTarget(ctx, workspace, targetFile)
	var buildsNothing interface{ BuildsNothing() bool }
	if errors.As(err, &buildsNothing) {
		return nil, noTargetBuildsFileError{file: targetFile}
	}
	if err != nil {
		return nil, fmt.Errorf("find owner target: %w", err)
	}
	patterns, err := targetscope.ParsePatterns([]string{project.TargetPattern})
	if err != nil {
		return nil, fmt.Errorf("read the pattern of project %s: %w", project.Name, err)
	}
	excludes, err := targetscope.ParsePatterns(project.ExcludePatterns)
	if err != nil {
		return nil, fmt.Errorf("read the excludes of project %s: %w", project.Name, err)
	}
	projectScope := targetscope.Of(patterns, excludes)
	scoped := projectScope.Narrow([]string{ownerTarget})
	if len(scoped) == 0 {
		deps.log.DebugContext(ctx, "target-file outside project scope, skipping", "file", targetFile, "target", ownerTarget, "project", project.Name)
		if projectScope.ContainsTarget(ownerTarget) {
			return nil, errTargetFileExcluded
		}
		return nil, errProjectOutOfScope
	}
	deps.log.DebugContext(ctx, "target-file analysis", "file", targetFile, "target", ownerTarget)
	return scoped, nil
}

func runProject(
	ctx context.Context,
	writer io.Writer,
	deps deps,
	workspace string,
	tenantID string,
	project declaredworkspace.Project,
	comparedBranch string,
	commitSHA, branch string,
	startedAt time.Time,
	opts RunOptions,
	interactive bool,
) (judgeworkspace.Result, error) {
	var cmdOpts []collectevidence.CommandOption
	scopedRun := false
	if opts.TargetFile != "" && deps.targetResolver != nil {
		scoped, narrowErr := narrowToTargetFile(ctx, deps, workspace, project, opts.TargetFile)
		if narrowErr != nil {
			return judgeworkspace.Result{}, narrowErr
		}
		cmdOpts = append(cmdOpts, collectevidence.WithScopedTargets(scoped))
		scopedRun = true
	}

	if len(project.ExcludePatterns) > 0 {
		cmdOpts = append(cmdOpts, collectevidence.WithExcludePatterns(project.ExcludePatterns))
	}
	if len(project.ToolSelection) > 0 {
		cmdOpts = append(cmdOpts, collectevidence.WithToolSelection(project.ToolSelection))
	}
	if len(project.BazelConfigs) > 0 {
		cmdOpts = append(cmdOpts, collectevidence.WithBazelConfigs(project.BazelConfigs))
	}
	cmdOpts = append(cmdOpts, collectevidence.WithCoverageOptions(collectevidence.CoverageOptions{
		TestSizeFilters:       project.CoverageOptions.TestSizeFilters,
		TestTagFilters:        project.CoverageOptions.TestTagFilters,
		InstrumentationFilter: project.CoverageOptions.InstrumentationFilter,
	}))
	cmdOpts = append(cmdOpts, collectevidence.WithDetectCycles(project.DetectsCycles))
	if bridges := bridgeSpecs(project); len(bridges) > 0 {
		cmdOpts = append(cmdOpts, collectevidence.WithBridges(bridges))
	}

	if comparedBranch == "" {
		comparedBranch = project.DefaultBranch
	}
	collectCmd, err := collectevidence.NewCommand(workspace, project.TargetPattern, project.Name, comparedBranch, project.Languages, opts.Quick, cmdOpts...)
	if err != nil {
		return judgeworkspace.Result{}, err
	}

	collected, err := withSpinner(writer, interactive, "collecting evidence", func() (collectevidence.Result, error) {
		return deps.collectEvH.Execute(ctx, collectCmd)
	})
	if err != nil {
		return judgeworkspace.Result{}, err
	}
	if collected.BuildWarning != "" {
		deps.log.Warn("bazel build had partial failures", "detail", collected.BuildWarning)
	}

	pipeDeps := judgeworkspace.Deps{
		Log:    deps.log,
		Submit: deps.submitH,
		Server: deps.sendToServer,
	}
	pipeOpts := judgeworkspace.Options{
		ProjectKey:       project.Key,
		Quick:            opts.Quick,
		Absolute:         opts.Absolute,
		NoBaselineUpdate: opts.NoBaselineUpdate,
		PartOfTheProject: scopedRun,
		PRNumber:         opts.PRNumber,
		PRTitle:          opts.PRTitle,
		PRAuthor:         opts.PRAuthor,
		PRBranch:         opts.PRBranch,
		PRTarget:         opts.PRTarget,
		TargetPattern:    project.TargetPattern,
		ExcludePatterns:  project.ExcludePatterns,
		Workspace:        workspace,
		ServerURL:        opts.ServerURL,
		DefaultBranch:    project.DefaultBranch,
		Gate:             gateOf(project),
	}
	return withSpinner(writer, interactive, "evaluating quality gate", func() (judgeworkspace.Result, error) {
		return judgeworkspace.RunProject(ctx, pipeDeps, workspace, collected, tenantID, project.ID, project.Name, commitSHA, branch, startedAt, pipeOpts)
	})
}

func withSpinner[T any](writer io.Writer, interactive bool, message string, operation func() (T, error)) (T, error) {
	if !interactive {
		return operation()
	}
	spinner := ui.NewSpinnerWithMessage(writer, message)
	go spinner.Run()
	result, err := operation()
	spinner.Stop()
	return result, err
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

func rulingLine(ruling finalize.RulingView, last bool) string {
	if ruling.WasNotEvaluated() {
		return render.RulingNotEvaluatedLine(ruling.Subtype, last)
	}
	return render.RulingLine(ruling.Subtype, ruling.Passed, ruling.Detail, last)
}

func declareGavelspace(ctx context.Context, deps deps, view declaredworkspace.Workspace, results []judgeworkspace.Result) {
	if deps.server == nil {
		return
	}
	judged := make(map[string]bool, len(results))
	for _, result := range results {
		if result.JudgedBy == judgeworkspace.JudgedByServer {
			judged[result.Name] = true
		}
	}
	keys := make([]string, 0, len(judged))
	for _, project := range view.Projects {
		if judged[project.Name] {
			keys = append(keys, project.Key)
		}
	}
	if len(keys) == 0 {
		return
	}
	err := deps.server.DeclareGavelspace(ctx, view.Gavelspace, keys)
	switch {
	case err == nil:
	case errors.Is(err, sendtoserver.ErrForbidden):
		deps.log.DebugContext(ctx, "the token may not declare the gavelspace on the server: it needs the project_sync scope", "gavelspace", view.Gavelspace)
	default:
		deps.log.WarnContext(ctx, "could not declare the gavelspace on the server", "gavelspace", view.Gavelspace, "error", err)
	}
}
