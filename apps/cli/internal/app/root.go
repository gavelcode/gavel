package app

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/spf13/cobra"

	gavelmcp "github.com/usegavel/gavel/apps/cli/mcp"
	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/declaredworkspace"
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
	"github.com/usegavel/gavel/core/workspace/application/initworkspace"
	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
	"github.com/usegavel/gavel/core/workspace/application/openworkspace"
	"github.com/usegavel/gavel/core/workspace/application/showprojects"
	"github.com/usegavel/gavel/core/workspace/application/validateworkspace"
	"github.com/usegavel/gavel/core/workspace/userinterface/cli/config"
	"github.com/usegavel/gavel/core/workspace/userinterface/cli/initgavel"
	"github.com/usegavel/gavel/core/workspace/userinterface/cli/projects"
	"github.com/usegavel/gavel/core/workspace/userinterface/cli/validate"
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
	LoadWsHandler      *loaddeclaration.Handler
	ValidateWorkspace  *validateworkspace.Handler
	InitWorkspace      *initworkspace.Handler
	OpenWorkspace      *openworkspace.Handler
	Languages          initgavel.Offer
	WorkspaceRegistrar declaredworkspace.Registrar
	Baselines          preparebaseline.BaselineRepository
	ShowProjects       *showprojects.Handler
	SourceContext      judgeworkspace.SourceContext

	Verifier judgeworkspace.StructureVerifier

	JudgeTargetResolver judgeworkspace.TargetResolver
	ServerConnector     judgeworkspace.ServerConnector
	ProjectGates        preparegate.ProjectGates
	SourceReader        sendtoserver.SourceReader
	RunsConnector       trends.RunsConnector
	RunsServers         listserverruns.Servers
	ReportsConnector    report.ReportsConnector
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

Gavel supports the languages gavel.yaml names: ` + strings.Join(deps.Languages.Languages(), ", ") + `. All analysis runs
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
	judgeCommand := judge.NewCommand(runner)
	root.AddCommand(judgeCommand)
	root.AddCommand(lint.NewCommand(runner))
	root.AddCommand(initgavel.NewCommand(deps.WorkspaceResolver, deps.InitWorkspace, initgavel.NewPrompts(deps.Languages)))
	root.AddCommand(validate.NewCommand(deps.WorkspaceResolver, deps.ValidateWorkspace))
	root.AddCommand(config.NewCommand(deps.WorkspaceResolver, deps.LoadWsHandler))
	root.AddCommand(projects.NewCommand(deps.WorkspaceResolver, deps.ShowProjects))
	root.AddCommand(report.NewCommand(deps.WorkspaceResolver, deps.ReportsConnector))
	root.AddCommand(trends.NewCommand(deps.RunsServers, deps.RunsConnector))
	root.AddCommand(gavelmcp.NewCommand(deps.Version))

	refuseUnknownWords(root)
	runner.MarkWhenRefused(judgeCommand)
	return root
}

func refuseUnknownWords(command *cobra.Command) {
	for _, child := range command.Commands() {
		refuseUnknownWords(child)
	}
	if command.HasSubCommands() || command.Args != nil {
		return
	}
	command.Args = func(command *cobra.Command, args []string) error {
		if len(args) == 0 {
			return nil
		}
		message := fmt.Sprintf("%s takes no arguments, and %q is not a flag", command.CommandPath(), args[0])
		var hints []string
		if command.Flags().Lookup("target-file") != nil {
			hints = append(hints, "--target-file for a file")
		}
		if command.Flags().Lookup("project") != nil {
			hints = append(hints, "--project for a project")
		}
		if len(hints) > 0 {
			message += "; use " + strings.Join(hints, ", ")
		}
		return errors.New(message)
	}
}
