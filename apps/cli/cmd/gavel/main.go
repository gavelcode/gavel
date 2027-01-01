package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/usegavel/gavel/apps/cli/internal/app"
	"github.com/usegavel/gavel/apps/cli/internal/projectbaselines"
	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/getbaseline"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	"github.com/usegavel/gavel/core/casefile/application/listserverruns"
	"github.com/usegavel/gavel/core/casefile/application/measurenewcode"
	parsecov "github.com/usegavel/gavel/core/casefile/application/parsecoverage"
	parsefind "github.com/usegavel/gavel/core/casefile/application/parsefindings"
	"github.com/usegavel/gavel/core/casefile/application/preparebaseline"
	"github.com/usegavel/gavel/core/casefile/application/recordbaseline"
	"github.com/usegavel/gavel/core/casefile/application/reportchecks"
	"github.com/usegavel/gavel/core/casefile/application/storedverdicts"
	"github.com/usegavel/gavel/core/casefile/application/submit"
	"github.com/usegavel/gavel/core/casefile/infrastructure/baselinefile"
	"github.com/usegavel/gavel/core/casefile/infrastructure/baselinefinder"
	"github.com/usegavel/gavel/core/casefile/infrastructure/bazel/collector"
	"github.com/usegavel/gavel/core/casefile/infrastructure/gavelserver"
	"github.com/usegavel/gavel/core/casefile/infrastructure/gavelspaceworkspace"
	"github.com/usegavel/gavel/core/casefile/infrastructure/github"
	"github.com/usegavel/gavel/core/casefile/infrastructure/lcov"
	casefilememory "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectgate"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectpolicy"
	"github.com/usegavel/gavel/core/casefile/infrastructure/sarif"
	"github.com/usegavel/gavel/core/casefile/infrastructure/sourcecode"
	"github.com/usegavel/gavel/core/casefile/infrastructure/sourcefiles"
	"github.com/usegavel/gavel/core/casefile/infrastructure/verdictfile"
	"github.com/usegavel/gavel/core/casefile/infrastructure/workspacefiles"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/judge"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
	"github.com/usegavel/gavel/core/platform/infrastructure/git"
	projectcreate "github.com/usegavel/gavel/core/project/application/create"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	"github.com/usegavel/gavel/core/project/application/updatequalitygate"
	projectmemory "github.com/usegavel/gavel/core/project/infrastructure/memory"
	"github.com/usegavel/gavel/core/workspace/application/initworkspace"
	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
	"github.com/usegavel/gavel/core/workspace/application/openworkspace"
	"github.com/usegavel/gavel/core/workspace/application/registerdeclared"
	"github.com/usegavel/gavel/core/workspace/application/resolveserver"
	"github.com/usegavel/gavel/core/workspace/application/showprojects"
	"github.com/usegavel/gavel/core/workspace/application/validateworkspace"
	"github.com/usegavel/gavel/core/workspace/infrastructure/archconfig"
	"github.com/usegavel/gavel/core/workspace/infrastructure/gavelconfig"
	"github.com/usegavel/gavel/core/workspace/infrastructure/installer"
	"github.com/usegavel/gavel/core/workspace/infrastructure/projectregistry"
	"github.com/usegavel/gavel/core/workspace/infrastructure/workspacefolders"
)

var version = "dev"

func connectServer(serverURL, token, gavelspace string) (judgeworkspace.RemoteServer, error) {
	client, err := gavelserver.New(serverURL, token, gavelserver.WithGavelspace(gavelspace))
	if err != nil {
		return nil, fmt.Errorf("connect to Gavel server: %w", err)
	}
	return client, nil
}

func connectRuns(keys listserverruns.ProjectKeys, logger *slog.Logger) func(serverURL, token string) (*listserverruns.Handler, error) {
	return func(serverURL, token string) (*listserverruns.Handler, error) {
		client, err := gavelserver.New(serverURL, token)
		if err != nil {
			return nil, fmt.Errorf("connect to Gavel server: %w", err)
		}
		return listserverruns.NewHandler(client, keys, listserverruns.WithLogger(logger)), nil
	}
}

func connectReports(verdicts storedverdicts.Verdicts) func(token, repo string) (*reportchecks.Handler, error) {
	return func(token, repo string) (*reportchecks.Handler, error) {
		publisher, err := github.NewChecksPublisherAt(token, repo, os.Getenv("GITHUB_API_URL"))
		if err != nil {
			return nil, fmt.Errorf("connect to GitHub checks: %w", err)
		}
		return reportchecks.NewHandler(verdicts, publisher), nil
	}
}

func main() {
	root := newRootCommand(os.Stderr)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	code := run(ctx, root, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func newRootCommand(stderr io.Writer) *cobra.Command {
	workspace, wsErr := bazel.WorkspaceDir()

	projectRepo := projectmemory.NewProjectRepository()
	projectPolicies := getpolicy.NewHandler(projectmemory.NewPolicyFinder(projectRepo))
	var baselineRepo preparebaseline.BaselineRepository
	if wsErr == nil {
		baselineRepo = baselinefile.NewRepository(workspace, projectPolicies)
	} else {
		baselineRepo = casefilememory.NewBaselineRepository()
	}
	caseFileRepo := casefilememory.NewCaseFileRepository()

	var sarifOpts []sarif.ParserOption
	if wsErr == nil {
		sarifOpts = append(sarifOpts, sarif.WithSourceReader(sarif.NewFileSourceReader(workspace)))
	}
	sarifParser := sarif.NewParser(sarifOpts...)
	lcovParser := lcov.NewParser()

	findingsHandler := parsefind.NewHandler(map[string]parsefind.Parser{"sarif": sarifParser})
	sourceReader := sourcecode.NewReader()
	coverageHandler := parsecov.NewHandler(map[string]parsecov.Parser{"lcov": lcovParser}, sourceReader)

	logLevel := new(slog.LevelVar)
	logLevel.Set(slog.LevelWarn)
	logger := slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: logLevel}))

	judgingPolicies := projectpolicy.NewTranslator(projectPolicies)
	createCFHandler := createcasefile.NewHandler(caseFileRepo, judgingPolicies, casefilememory.LocalRegistry{})
	ingestEvHandler := ingestevidence.NewHandler(caseFileRepo, ingestevidence.DiscardedFileCoverage{})
	recordBaselineHandler := recordbaseline.NewHandler(caseFileRepo, judgingPolicies, baselineRepo, recordbaseline.WithLogger(logger))
	finalizeHandler := finalize.NewHandler(caseFileRepo, judgingPolicies, baselineRepo, recordBaselineHandler, finalize.WithLogger(logger))
	nccHandler := measurenewcode.NewHandler(sourceReader)

	bazelRun := runner.NewBazel(runner.NewExecRunner(logger), logger)
	bazelRunner := collector.NewBatchRunner(collector.NewBazelRunner(bazelRun))
	findingsCollector := collector.NewBazelFindingsCollector(bazelRunner)
	bazelCoverage := collector.NewBazelCoverageCollector(bazelRunner)
	archCollector := collector.NewBazelArchitectureCollector(bazelRunner)
	bridgeCollector := collector.NewBazelBridgeCollector(bazelRunner)
	sourceContext := git.NewSourceContext()

	collectEvHandler := collectevidence.NewHandler(
		findingsCollector, bazelCoverage, archCollector,
		findingsHandler, coverageHandler,
		nccHandler,
		collectevidence.WithChangedLinesSource(sourceContext),
		collectevidence.WithToolExecutionParser(sarifParser),
		collectevidence.WithBridgeCollector(bridgeCollector, sarif.NewBridgeSubmissions()),
		collectevidence.WithBatcher(bazelRunner),
	)
	inst := installer.NewInstaller()
	submitHandler := submit.NewHandler(createCFHandler, ingestEvHandler, finalizeHandler, submit.WithLogger(logger))
	projectRegistry := projectregistry.New(projectcreate.NewHandler(projectRepo))
	loadWsHandler := loaddeclaration.NewHandler(gavelconfig.NewWorkspaceFinder(), projectRegistry, inst,
		loaddeclaration.WithArchPolicyLoader(archconfig.NewPolicyLoader()),
		loaddeclaration.WithLogger(logger),
	)
	registerDeclaredHandler := registerdeclared.NewHandler(projectRegistry)
	openWorkspaceHandler := openworkspace.NewHandler(loadWsHandler, registerDeclaredHandler)
	archPolicies := archconfig.NewPolicyLoader()
	initWorkspaceHandler := initworkspace.NewHandler(initworkspace.Dependencies{
		Files:        gavelconfig.NewDeclarationFile(),
		Loader:       loadWsHandler,
		Rules:        projectRegistry,
		Architecture: archPolicies,
		Folders:      workspacefolders.NewSource(),
		Installer:    inst,
		Catalog:      inst,
	})
	showProjectsHandler := showprojects.NewHandler(openWorkspaceHandler, projectbaselines.New(getbaseline.NewHandler(judgingPolicies, baselinefinder.New(baselineRepo), casefilememory.LocalRegistry{}, casefilememory.LocalRegistry{})))

	deps := app.Deps{
		Version:           version,
		WorkspaceResolver: bazel.WorkspaceDir,
		Logger:            logger,
		LogLevel:          logLevel,
		FindingsHandler:   findingsHandler,
		CoverageHandler:   coverageHandler,
		SubmitHandler:     submitHandler,
		CollectEvHandler:  collectEvHandler,
		LoadWsHandler:     loadWsHandler,
		ValidateWorkspace: validateworkspace.NewHandler(inst, loadWsHandler, showProjectsHandler, projectbaselines.NewFolders(baselinefile.BaselinesOfNobody),
			validateworkspace.Checks{Bazel: bazelRun, Unreadable: inst, Architecture: archPolicies, Init: initWorkspaceHandler},
		),
		InitWorkspace:       initWorkspaceHandler,
		OpenWorkspace:       openWorkspaceHandler,
		Languages:           inst,
		WorkspaceRegistrar:  gavelspaceworkspace.New(openWorkspaceHandler),
		Baselines:           baselineRepo,
		ShowProjects:        showProjectsHandler,
		SourceContext:       sourceContext,
		Verifier:            inst.WithoutTooling(),
		JudgeTargetResolver: bazelRun,
		ServerConnector:     connectServer,
		ProjectGates:        projectgate.New(updatequalitygate.NewHandler(projectRepo)),
		SourceReader:        sourcefiles.NewReader(),
		RunsServers:         gavelspaceworkspace.NewRunsServers(resolveserver.NewHandler(gavelconfig.NewWorkspaceFinder()), bazel.WorkspaceDir),
		RunsConnector:       connectRuns(gavelspaceworkspace.NewProjectKeys(loadWsHandler, bazel.WorkspaceDir), logger),
		ReportsConnector:    connectReports(verdictfile.Store{}),
		Verdicts:            verdictfile.Store{},
		WorkspaceFiles:      workspacefiles.Disk{},
	}

	return app.NewRootCommand(deps)
}

func run(ctx context.Context, root *cobra.Command, args []string, stdout, stderr io.Writer) int {
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)
	if err := root.ExecuteContext(ctx); err != nil {
		if !errors.Is(err, judge.ErrVerdictFail) {
			root.PrintErrln(err)
		}
		return 1
	}
	return 0
}
