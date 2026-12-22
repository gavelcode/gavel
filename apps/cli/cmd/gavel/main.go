package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/usegavel/gavel/apps/cli/internal/app"
	"github.com/usegavel/gavel/core/casefile/application/classify"
	"github.com/usegavel/gavel/core/casefile/application/classifyarch"
	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/getbaseline"
	ingestcov "github.com/usegavel/gavel/core/casefile/application/ingestcoverage"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	ingestfind "github.com/usegavel/gavel/core/casefile/application/ingestfindings"
	"github.com/usegavel/gavel/core/casefile/application/ingestncc"
	corejudge "github.com/usegavel/gavel/core/casefile/application/judge"
	"github.com/usegavel/gavel/core/casefile/application/preparebaseline"
	"github.com/usegavel/gavel/core/casefile/application/submit"
	"github.com/usegavel/gavel/core/casefile/infrastructure/baselinefile"
	"github.com/usegavel/gavel/core/casefile/infrastructure/lcov"
	casefilememory "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectpolicy"
	"github.com/usegavel/gavel/core/casefile/infrastructure/sarif"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/judge"
	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
	"github.com/usegavel/gavel/core/gavelspace/infrastructure/gavelconfig"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/collector"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/collector/composite"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/installer"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
	"github.com/usegavel/gavel/core/platform/infrastructure/git"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	"github.com/usegavel/gavel/core/project/infrastructure/archconfig"
	projectmemory "github.com/usegavel/gavel/core/project/infrastructure/memory"
	"github.com/usegavel/gavel/core/supporting/application/analyzetarget"
)

var version = "dev"

func main() {
	workspace, wsErr := bazel.WorkspaceDir()

	projectRepo := projectmemory.NewProjectRepository()
	projectPolicies := getpolicy.NewHandler(projectRepo)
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

	findingsHandler := ingestfind.NewHandler(map[string]ingestfind.Parser{"sarif": sarifParser})
	coverageHandler := ingestcov.NewHandler(map[string]ingestcov.Parser{"lcov": lcovParser})

	logLevel := new(slog.LevelVar)
	logLevel.Set(slog.LevelWarn)
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: logLevel}))

	classifyHandler := classify.NewHandler(baselineRepo)
	judgingPolicies := projectpolicy.NewTranslator(projectPolicies)
	judgeHandler := corejudge.NewHandler(caseFileRepo, judgingPolicies)
	createCFHandler := createcasefile.NewHandler(caseFileRepo, judgingPolicies)
	ingestEvHandler := ingestevidence.NewHandler(caseFileRepo)
	finalizeHandler := finalize.NewHandler(caseFileRepo, judgingPolicies, baselineRepo, classifyHandler, judgeHandler, nil, finalize.WithLogger(logger))
	nccHandler := ingestncc.NewHandler(lcovParser)
	classifyArchHandler := classifyarch.NewHandler()

	bazelRunner := collector.NewBatchRunner(collector.NewBazelRunner())
	findingsCollector := collector.NewBazelFindingsCollector(bazelRunner, findingsHandler)
	bazelCoverage := collector.NewBazelCoverageCollector(bazelRunner)
	vitestCoverage := collector.NewVitestCoverageCollector(logger)
	coverageCollector := composite.NewCoverageCollector(bazelCoverage, vitestCoverage)
	archCollector := collector.NewBazelArchitectureCollector(bazelRunner)
	bridgeCollector := collector.NewBazelBridgeCollector(bazelRunner, findingsHandler)
	sourceContext := git.NewSourceContext()

	collectEvHandler := collectevidence.NewHandler(
		findingsCollector, coverageCollector, archCollector,
		findingsHandler, coverageHandler,
		classifyArchHandler, nccHandler,
		collectevidence.WithChangedLinesSource(sourceContext),
		collectevidence.WithPerLineParser(lcovParser),
		collectevidence.WithToolExecutionParser(sarifParser),
		collectevidence.WithBridgeCollector(bridgeCollector),
		collectevidence.WithBatcher(bazelRunner),
	)
	inst := installer.NewInstaller()
	submitHandler := submit.NewHandler(createCFHandler, ingestEvHandler, finalizeHandler)
	loadWsHandler := loadgavelspace.NewHandler(gavelconfig.NewWorkspaceFinder(),
		loadgavelspace.WithArchPolicyLoader(archconfig.NewPolicyLoader()),
		loadgavelspace.WithProjectSaver(projectRepo),
		loadgavelspace.WithLogger(logger),
	)
	execRunner := runner.NewExecRunner()
	targetResolver := runner.NewBazelTargetResolver(execRunner)
	targetAnalyzer := runner.NewBazelTargetAnalyzer(execRunner)
	analyzeHandler := analyzetarget.NewHandler(targetAnalyzer)

	deps := app.Deps{
		Version:             version,
		WorkspaceResolver:   bazel.WorkspaceDir,
		Logger:              logger,
		LogLevel:            logLevel,
		FindingsHandler:     findingsHandler,
		CoverageHandler:     coverageHandler,
		SubmitHandler:       submitHandler,
		CollectEvHandler:    collectEvHandler,
		LoadWsHandler:       loadWsHandler,
		Baselines:           baselineRepo,
		GetBaselineHandler:  getbaseline.NewHandler(judgingPolicies, baselineRepo),
		SourceContext:       sourceContext,
		TargetQuery:         runner.NewBazelTargetQuery(execRunner),
		Verifier:            inst,
		ConfigInstaller:     inst,
		ToolCatalog:         inst,
		AnalyzeHandler:      analyzeHandler,
		JudgeTargetResolver: targetResolver,
		WatchTargetResolver: targetResolver,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	root := app.NewRootCommand(deps)
	root.SetContext(ctx)
	if err := root.Execute(); err != nil {
		if !errors.Is(err, judge.ErrVerdictFail) {
			root.PrintErrln(err)
		}
		os.Exit(1)
	}
}
