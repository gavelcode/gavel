package app

import (
	"log/slog"

	"github.com/spf13/cobra"

	gavelmcp "github.com/usegavel/gavel/apps/cli/mcp"
	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/declaredworkspace"
	"github.com/usegavel/gavel/core/casefile/application/getbaseline"
	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	"github.com/usegavel/gavel/core/casefile/application/listserverruns"
	parsecov "github.com/usegavel/gavel/core/casefile/application/parsecoverage"
	parsefind "github.com/usegavel/gavel/core/casefile/application/parsefindings"
	"github.com/usegavel/gavel/core/casefile/application/preparebaseline"
	"github.com/usegavel/gavel/core/casefile/application/preparegate"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	"github.com/usegavel/gavel/core/casefile/application/storedverdicts"
	"github.com/usegavel/gavel/core/casefile/application/submit"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/judge"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/lint"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/report"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/trends"
	"github.com/usegavel/gavel/core/gavelspace/application/initworkspace"
	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
	"github.com/usegavel/gavel/core/gavelspace/application/openworkspace"
	"github.com/usegavel/gavel/core/gavelspace/application/validateworkspace"
	"github.com/usegavel/gavel/core/gavelspace/userinterface/cli/config"
	"github.com/usegavel/gavel/core/gavelspace/userinterface/cli/initgavel"
	"github.com/usegavel/gavel/core/gavelspace/userinterface/cli/projects"
	"github.com/usegavel/gavel/core/gavelspace/userinterface/cli/validate"
)

type Deps struct {
	Version string

	WorkspaceResolver func() (string, error)
	Logger            *slog.Logger
	LogLevel          *slog.LevelVar

	FindingsHandler    *parsefind.Handler
	CoverageHandler    *parsecov.Handler
	SubmitHandler      *submit.Handler
	CollectEvHandler   *collectevidence.Handler
	LoadWsHandler      *loadgavelspace.Handler
	ValidateWorkspace  *validateworkspace.Handler
	InitWorkspace      *initworkspace.Handler
	OpenWorkspace      *openworkspace.Handler
	Languages          initgavel.Offer
	WorkspaceRegistrar declaredworkspace.Registrar
	Baselines          preparebaseline.BaselineRepository
	GetBaselineHandler *getbaseline.Handler
	SourceContext      judgeworkspace.SourceContext

	Verifier judgeworkspace.StructureVerifier

	JudgeTargetResolver judgeworkspace.TargetResolver
	ServerConnector     judgeworkspace.ServerConnector
	ProjectGates        preparegate.ProjectGates
	SourceReader        sendtoserver.SourceReader
	RunsConnector       trends.RunsConnector
	RunsServers         listserverruns.Servers
	ChecksPublisher     report.PublisherFactory
	Verdicts            storedverdicts.Verdicts
	WorkspaceFiles      judgeworkspace.WorkspaceFiles
}

func NewRootCommand(deps Deps) *cobra.Command {
	var verbose bool
	root := &cobra.Command{
		Use:     "gavel",
		Version: deps.Version,
		Short:   "Gavel CLI — monorepo Bazel quality analyzer",
		Long: `Gavel is a quality gate tool for Bazel monorepos. It runs static analyzers
(PMD, SpotBugs, golangci-lint, ESLint, Clippy, Ruff, Bandit, and more) as Bazel
aspects, collects coverage via bazel coverage, enforces architecture constraints,
and evaluates a configurable quality gate to produce a pass/fail verdict.

Gavel supports Go, Java, Kotlin, Python, TypeScript, and Rust. All analysis runs
through Bazel's action cache for fast incremental builds.

Start with 'gavel init' to set up a workspace, then 'gavel judge' to analyze.`,
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRun: func(_ *cobra.Command, _ []string) {
			if verbose {
				deps.LogLevel.Set(slog.LevelDebug)
			}
		},
	}
	root.PersistentFlags().BoolVar(&verbose, "verbose", false, "Enable debug logging")

	runner := judge.NewRunner(judgeworkspace.NewHandler(judgeworkspace.Dependencies{
		Submit:         deps.SubmitHandler,
		Collect:        deps.CollectEvHandler,
		Registrar:      deps.WorkspaceRegistrar,
		Baselines:      deps.Baselines,
		SourceContext:  deps.SourceContext,
		Verifier:       deps.Verifier,
		Files:          deps.WorkspaceFiles,
		TargetResolver: deps.JudgeTargetResolver,
		Connector:      deps.ServerConnector,
		Sources:        deps.SourceReader,
		ProjectGates:   deps.ProjectGates,
		Verdicts:       deps.Verdicts,
		Log:            deps.Logger,
	}), deps.WorkspaceResolver, deps.Logger)
	root.AddCommand(judge.NewCommand(runner))
	root.AddCommand(lint.NewCommand(runner))
	root.AddCommand(initgavel.NewCommand(deps.WorkspaceResolver, deps.InitWorkspace, initgavel.NewPrompts(deps.Languages)))
	root.AddCommand(validate.NewCommand(deps.WorkspaceResolver, deps.ValidateWorkspace))
	root.AddCommand(config.NewCommand(deps.WorkspaceResolver, deps.LoadWsHandler))
	root.AddCommand(projects.NewCommand(deps.WorkspaceResolver, deps.OpenWorkspace, NewBaselineSummary(deps.GetBaselineHandler)))
	root.AddCommand(report.NewCommand(deps.Verdicts, deps.WorkspaceResolver, deps.ChecksPublisher))
	root.AddCommand(trends.NewCommand(deps.RunsServers, deps.RunsConnector))
	root.AddCommand(gavelmcp.NewCommand(deps.Version))

	return root
}
