package app_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/apps/cli/internal/app"
	"github.com/usegavel/gavel/core/casefile/application/affectedtargets"
	"github.com/usegavel/gavel/core/casefile/application/analyzetarget"
	"github.com/usegavel/gavel/core/casefile/application/declaredworkspace"
	"github.com/usegavel/gavel/core/casefile/application/listserverruns"
	"github.com/usegavel/gavel/core/casefile/application/reportchecks"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/judge"
	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
)

func TestNewRootCommandHasExpectedSubcommands(t *testing.T) {
	deps := minimalDeps()
	root := app.NewRootCommand(deps)

	expected := []string{"judge", "lint", "init", "validate", "watch", "config", "projects", "report", "trends", "mcp"}
	var names []string
	for _, cmd := range root.Commands() {
		names = append(names, cmd.Name())
	}
	assert.ElementsMatch(t, expected, names)
}

func TestNewRootCommandHasVerboseFlag(t *testing.T) {
	deps := minimalDeps()
	root := app.NewRootCommand(deps)

	flag := root.PersistentFlags().Lookup("verbose")
	require.NotNil(t, flag)
	assert.Equal(t, "false", flag.DefValue)
}

func TestNewRootCommandUsageAndShort(t *testing.T) {
	deps := minimalDeps()
	root := app.NewRootCommand(deps)

	assert.Equal(t, "gavel", root.Use)
	assert.NotEmpty(t, root.Short)
}

func TestVerboseFlagSetsDebugLogLevel(t *testing.T) {
	logLevel := new(slog.LevelVar)
	logLevel.Set(slog.LevelWarn)

	deps := minimalDeps()
	deps.LogLevel = logLevel

	root := app.NewRootCommand(deps)
	noop := &cobra.Command{Use: "noop", RunE: func(*cobra.Command, []string) error { return nil }}
	root.AddCommand(noop)
	root.SetArgs([]string{"--verbose", "noop"})
	require.NoError(t, root.Execute())

	assert.Equal(t, slog.LevelDebug, logLevel.Level())
}

func TestNewRootCommandSetsVersion(t *testing.T) {
	deps := minimalDeps()
	deps.Version = "1.2.3"
	root := app.NewRootCommand(deps)

	assert.Equal(t, "1.2.3", root.Version)
}

func TestVersionFlagPrintsVersion(t *testing.T) {
	deps := minimalDeps()
	deps.Version = "1.2.3"
	root := app.NewRootCommand(deps)

	var out bytes.Buffer
	root.SetOut(&out)
	root.SetArgs([]string{"--version"})
	require.NoError(t, root.Execute())

	assert.Contains(t, out.String(), "1.2.3")
}

func minimalDeps() app.Deps {
	logLevel := new(slog.LevelVar)
	return app.Deps{
		WorkspaceResolver:  func() (string, error) { return "/tmp", nil },
		Logger:             slog.Default(),
		LogLevel:           logLevel,
		Verifier:           stubVerifier{},
		Architecture:       stubArchitecture{},
		ConfigInstaller:    stubInstaller{},
		ToolCatalog:        stubCatalog{},
		ServerConnector:    func(string, string) (judge.RemoteServer, error) { return nil, errors.New("no server") },
		SourceReader:       stubSources{},
		WorkspaceRegistrar: stubRegistrar{},
		ChecksPublisher:    func(string, string) (reportchecks.Publisher, error) { return nil, errors.New("no github") },
		RunsConnector:      func(string, string) (*listserverruns.Handler, error) { return nil, errors.New("no server") },
		AnalyzeHandler:     analyzetarget.NewHandler(stubAnalyzer{}),
		AffectedHandler:    affectedtargets.NewHandler(stubFinder{}),
		BazelVersion:       func(context.Context, string) string { return "unknown" },
	}
}

type stubAnalyzer struct{}

func (stubAnalyzer) Analyze(context.Context, string, string, []string) (analyzetarget.Analysis, error) {
	return analyzetarget.Analysis{}, nil
}

type stubFinder struct{}

func (stubFinder) FindAffectedTargets(context.Context, string, []string, string) ([]string, string, error) {
	return nil, "", nil
}

type stubRegistrar struct{}

func (stubRegistrar) Register(context.Context, string, string, string) (declaredworkspace.Workspace, error) {
	return declaredworkspace.Workspace{}, nil
}

type stubSources struct{}

func (stubSources) ReadSource(string, string) ([]byte, error) { return nil, nil }

type stubArchitecture struct{}

func (stubArchitecture) VerifyArchitecture(string) string { return "" }

type stubVerifier struct{}

func (stubVerifier) VerifyStructure(string) ([]string, error) { return nil, nil }

type stubInstaller struct{}

func (stubInstaller) Install(string, []string, ...loadgavelspace.BridgeView) (map[string]bool, error) {
	return nil, nil
}

type stubCatalog struct{}

func (stubCatalog) Catalog([]string) ([]string, []string) { return nil, nil }
func (stubCatalog) ToolsForLanguage(string) []string      { return nil }
