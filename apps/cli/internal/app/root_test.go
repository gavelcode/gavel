package app_test

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"iter"
	"log/slog"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/apps/cli/internal/app"
	"github.com/usegavel/gavel/apps/cli/internal/projectbaselines"
	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	"github.com/usegavel/gavel/core/casefile/application/declaredworkspace"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/getbaseline"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	"github.com/usegavel/gavel/core/casefile/application/listserverruns"
	"github.com/usegavel/gavel/core/casefile/application/recordbaseline"
	"github.com/usegavel/gavel/core/casefile/application/reportchecks"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	"github.com/usegavel/gavel/core/casefile/application/submit"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/judgingpolicy"
	casefilememory "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectpolicy"
	"github.com/usegavel/gavel/core/casefile/infrastructure/verdictfile"
	"github.com/usegavel/gavel/core/casefile/infrastructure/workspacefiles"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	projectmemory "github.com/usegavel/gavel/core/project/infrastructure/memory"
	"github.com/usegavel/gavel/core/workspace/application/initworkspace"
	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
	"github.com/usegavel/gavel/core/workspace/application/openworkspace"
	"github.com/usegavel/gavel/core/workspace/application/registerdeclared"
	"github.com/usegavel/gavel/core/workspace/application/showprojects"
	"github.com/usegavel/gavel/core/workspace/application/validateworkspace"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/archpolicy"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/declaration"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/declaredproject"
)

func TestNewRootCommandHasExpectedSubcommands(t *testing.T) {
	deps := minimalDeps()
	root := app.NewRootCommand(deps)

	expected := []string{"judge", "lint", "init", "validate", "config", "projects", "report", "trends", "mcp"}
	names := make([]string, 0, len(root.Commands()))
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
	openWorkspace := openworkspace.NewHandler(stubLoader{}, stubRegisterDeclared{})
	showProjects := showprojects.NewHandler(openWorkspace, projectbaselines.New(getbaseline.NewHandler(stubPolicies{}, stubBaselineFinder{}, casefilememory.LocalRegistry{}, casefilememory.LocalRegistry{})))
	return app.Deps{
		WorkspaceResolver:   func() (string, error) { return "/tmp", nil },
		Logger:              slog.Default(),
		LogLevel:            logLevel,
		Verifier:            stubVerifier{},
		ValidateWorkspace:   validateworkspace.NewHandler(stubWorkspaceVerifier{}, stubLoader{}, showProjects, projectbaselines.NewFolders(func(string, []string) ([]string, error) { return nil, nil }), stubValidateChecks()),
		InitWorkspace:       initworkspace.NewHandler(stubInitDependencies()),
		ServerConnector:     func(string, string, string) (judgeworkspace.RemoteServer, error) { return nil, errors.New("no server") },
		SourceReader:        stubSources{},
		ProjectGates:        stubGates{},
		WorkspaceRegistrar:  stubRegistrar{},
		SubmitHandler:       stubSubmit(),
		CollectEvHandler:    collectevidence.NewHandler(nil, nil, nil, nil, nil, nil),
		Baselines:           casefiletest.NewBaselines(),
		SourceContext:       stubSource{},
		JudgeTargetResolver: stubOwners{},
		ReportsConnector:    func(string, string) (*reportchecks.Handler, error) { return nil, errors.New("no github") },
		Verdicts:            verdictfile.Store{},
		WorkspaceFiles:      workspacefiles.Disk{},
		RunsConnector:       func(string, string) (*listserverruns.Handler, error) { return nil, errors.New("no server") },
		RunsServers:         stubServers{},
		Languages:           stubLanguages{},
		LoadWsHandler:       loaddeclaration.NewHandler(stubFinder{}, stubProjectRules{}, stubLanguages{}),
		OpenWorkspace:       openWorkspace,
		ShowProjects:        showProjects,
	}
}

type stubLanguages struct{}

func (stubLanguages) Languages() []string              { return []string{"go"} }
func (stubLanguages) ToolsForLanguage(string) []string { return []string{"golangci-lint"} }

type stubRegistrar struct{}

func (stubRegistrar) Register(context.Context, declaredworkspace.Request) (declaredworkspace.Workspace, error) {
	return declaredworkspace.Workspace{}, nil
}

func (stubRegistrar) Declared(context.Context, declaredworkspace.Request) ([]string, error) {
	return nil, nil
}

type stubServers struct{}

func (stubServers) Resolve(context.Context, string, string) (listserverruns.Server, error) {
	return listserverruns.Server{}, nil
}

type stubGates struct{}

func (stubGates) Enforce(context.Context, tenant.TenantID, projectvo.ProjectID, sendtoserver.Gate) error {
	return nil
}

type stubSources struct{}

func (stubSources) ReadSource(string, string) ([]byte, error) { return nil, nil }

type stubVerifier struct{}

func (stubVerifier) VerifyStructure(string) ([]string, error) { return nil, nil }

func (stubVerifier) VerifyTooling(string, map[string][]string) ([]string, error) { return nil, nil }

type stubWorkspaceVerifier struct{}

func (stubWorkspaceVerifier) VerifyStructure(string, map[string][]string) ([]string, error) {
	return nil, nil
}

func (stubWorkspaceVerifier) VerifyByHand(string) ([]string, error) { return nil, nil }

func (stubWorkspaceVerifier) VerifyStructureWithoutTooling(string) ([]string, error) {
	return nil, nil
}

type stubLoader struct{}

func (stubLoader) Execute(context.Context, loaddeclaration.Query) (loaddeclaration.Result, error) {
	return loaddeclaration.Result{}, errors.New("no config")
}

type stubFiles struct{}

func (stubFiles) Locate(string, string) (string, bool)        { return "", false }
func (stubFiles) Write(string, declaration.Declaration) error { return nil }
func (stubFiles) Copy(string, string) error                   { return nil }
func (stubFiles) Landing(path string) (string, bool)          { return path, false }
func (stubFiles) Present(string) bool                         { return false }
func (stubFiles) Read(string) ([]byte, fs.FileMode, error)    { return nil, 0, nil }
func (stubFiles) Stage([]byte) (string, func(), error)        { return "", func() {}, nil }
func (stubFiles) Put(string, []byte, fs.FileMode) error       { return nil }
func (stubFiles) Reads(string) bool                           { return false }

type stubRules struct{}

func (stubRules) Preview(tenant.TenantID, declaredproject.Project) (loaddeclaration.ProjectDraft, error) {
	return loaddeclaration.ProjectDraft{}, nil
}

type stubArchitectureFile struct{}

func (stubArchitectureFile) LoadPolicy(string) (archpolicy.Policy, error) {
	return archpolicy.Policy{}, loaddeclaration.ErrNoArchPolicy
}
func (stubArchitectureFile) Write(string, archpolicy.Policy) error { return nil }

type stubWalk struct{}

func (stubWalk) Folders() iter.Seq[string] { return func(func(string) bool) {} }
func (stubWalk) Err() error                { return nil }

type stubFolders struct{}

func (stubFolders) Walk(string) initworkspace.FolderWalk { return stubWalk{} }

type stubInstaller struct{}

func (stubInstaller) Install(string, map[string][]string, ...loaddeclaration.BridgeView) (map[string]bool, error) {
	return nil, nil
}

func (stubInstaller) Check(string, map[string][]string, ...loaddeclaration.BridgeView) error {
	return nil
}
func (stubInstaller) ModulesAtAnotherVersion(string) ([]string, error) { return nil, nil }
func (stubInstaller) Writes(string) []string                           { return nil }

func (stubInstaller) ModulesFor(string, map[string][]string) ([]string, error) { return nil, nil }

type stubCatalog struct{}

func (stubCatalog) Catalog(map[string][]string) []string { return nil }
func (stubCatalog) ToolsForLanguage(string) []string     { return nil }

func stubInitDependencies() initworkspace.Dependencies {
	return initworkspace.Dependencies{
		Files: stubFiles{}, Loader: stubLoader{}, Rules: stubRules{}, Architecture: stubArchitectureFile{},
		Folders: stubFolders{}, Installer: stubInstaller{}, Catalog: stubCatalog{},
	}
}

func stubSubmit() *submit.Handler {
	projects := projectmemory.NewProjectRepository()
	caseFiles := casefilememory.NewCaseFileRepository()
	baselines := casefiletest.NewBaselines()
	policies := projectpolicy.NewTranslator(getpolicy.NewHandler(projectmemory.NewPolicyFinder(projects)))
	return submit.NewHandler(
		createcasefile.NewHandler(caseFiles, policies, casefilememory.LocalRegistry{}),
		ingestevidence.NewHandler(caseFiles, ingestevidence.DiscardedFileCoverage{}),
		finalize.NewHandler(caseFiles, policies, baselines, recordbaseline.NewHandler(caseFiles, policies, baselines)),
	)
}

type stubSource struct{}

func (stubSource) CommitSHA(context.Context, string) (string, error) { return "abc", nil }
func (stubSource) Branch(context.Context, string) (string, error)    { return "main", nil }
func (stubSource) Changes(context.Context, string) ([]string, []string, error) {
	return nil, nil, nil
}

type stubOwners struct{}

func (stubOwners) FindOwnerTarget(context.Context, string, string) (string, error) { return "", nil }

func (stubOwners) ReadsFile(context.Context, string, string, string, map[string][]string, bool) (bool, error) {
	return true, nil
}

func (stubOwners) FilesListedBy(context.Context, string, []string, []string) (map[string]bool, error) {
	return nil, nil
}

type stubFinder struct{}

func (stubFinder) Load(string, string) (loaddeclaration.Found, error) {
	return loaddeclaration.Found{}, errors.New("no config")
}

type stubProjectRules struct{}

func (stubProjectRules) Preview(tenant.TenantID, declaredproject.Project) (loaddeclaration.ProjectDraft, error) {
	return loaddeclaration.ProjectDraft{}, nil
}

type stubRegisterDeclared struct{}

func (stubRegisterDeclared) Execute(context.Context, registerdeclared.Command) (registerdeclared.Result, error) {
	return registerdeclared.Result{}, nil
}

type stubPolicies struct{}

func (stubPolicies) ForProject(context.Context, tenant.TenantID, projectvo.ProjectID) (judgingpolicy.Policy, error) {
	return judgingpolicy.Policy{}, errors.New("no policy")
}

type stubBaselineFinder struct{}

func (stubBaselineFinder) Find(context.Context, tenant.TenantID, projectvo.ProjectID, ...casefilevo.Branch) (getbaseline.Result, bool, error) {
	return getbaseline.Result{}, false, nil
}

func TestRootHelpNamesTheLanguagesOfTheCatalog(t *testing.T) {
	deps := minimalDeps()
	deps.Languages = stubOffer{languages: []string{"go", "java", "rust"}}
	root := app.NewRootCommand(deps)

	var out bytes.Buffer
	root.SetOut(&out)
	root.SetArgs([]string{"--help"})
	require.NoError(t, root.Execute())

	assert.Contains(t, out.String(), "go, java, rust")
	assert.NotContains(t, out.String(), "Kotlin")
}

type stubOffer struct{ languages []string }

func (offer stubOffer) Languages() []string              { return offer.languages }
func (offer stubOffer) ToolsForLanguage(string) []string { return nil }

func TestVerboseFlagSetsTheLogLevelToDebug(t *testing.T) {
	deps := minimalDeps()
	root := app.NewRootCommand(deps)
	root.SetOut(&bytes.Buffer{})
	root.SetArgs([]string{"--verbose", "completion", "bash"})

	require.NoError(t, root.Execute())

	assert.Equal(t, slog.LevelDebug, deps.LogLevel.Level())
}

func leaves(command *cobra.Command) []*cobra.Command {
	if !command.HasSubCommands() {
		return []*cobra.Command{command}
	}
	var found []*cobra.Command
	for _, child := range command.Commands() {
		found = append(found, leaves(child)...)
	}
	return found
}

func TestEveryCommandWithoutArgumentsRefusesAWordItDoesNotUnderstand(t *testing.T) {
	root := app.NewRootCommand(minimalDeps())

	for _, command := range leaves(root) {
		t.Run(command.CommandPath(), func(t *testing.T) {
			require.NotNil(t, command.Args, "a command takes its arguments or refuses them")
			require.NoError(t, command.Args(command, nil))
			err := command.Args(command, []string{"internal/a.go"})
			require.Error(t, err)
			assert.Contains(t, err.Error(), "internal/a.go")
			assert.Contains(t, err.Error(), command.CommandPath())
		})
	}
}

func TestLintAndJudgeSayWhichFlagsTakeAFileAndAProject(t *testing.T) {
	root := app.NewRootCommand(minimalDeps())
	wanted := map[string]string{
		"lint":  "use --target-file for a file, --project for a project",
		"judge": "use --project for a project",
	}

	for name, hint := range wanted {
		command, _, err := root.Find([]string{name})
		require.NoError(t, err)

		err = command.Args(command, []string{"billing"})

		require.Error(t, err, name)
		assert.Contains(t, err.Error(), hint, name)
	}
}

type stubBazelFiles struct{}

func (stubBazelFiles) CheckFiles(context.Context, string, []string, string) ([]string, error) {
	return nil, nil
}

type stubUnreadableFiles struct{}

func (stubUnreadableFiles) VerifyUnreadable(string) ([]string, error) { return nil, nil }

type stubInitRehearsal struct{}

func (stubInitRehearsal) Rehearse(context.Context, string, string) error { return nil }

func stubValidateChecks() validateworkspace.Checks {
	return validateworkspace.Checks{Bazel: stubBazelFiles{}, Unreadable: stubUnreadableFiles{}, Architecture: stubArchitectureFile{}, Init: stubInitRehearsal{}}
}
