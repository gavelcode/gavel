package initworkspace_test

import (
	"context"
	"errors"
	"io/fs"
	"iter"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/projecttest"
	"github.com/usegavel/gavel/core/workspace/application/initworkspace"
	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/analysisplan"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/archpolicy"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/declaration"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/declaredproject"
	workspacevo "github.com/usegavel/gavel/core/workspace/domain/valueobjects/workspace"
	"github.com/usegavel/gavel/core/workspace/workspacetest"
)

const (
	workspace = "/repo"
	rootFile  = "/repo/gavel.yaml"
)

type world struct {
	events []string

	locatedPath   string
	exists        bool
	explicitSeen  string
	declaration   *declaration.Declaration
	writtenTo     string
	copiedFrom    string
	copiedTo      string
	writeErr      error
	copyErr       error
	loadResult    loaddeclaration.Result
	loadErr       error
	loadedWith    loaddeclaration.Query
	refused       map[string]error
	policy        *archpolicy.Policy
	policyErr     error
	policyChecked bool
	policyWritten *archpolicy.Policy
	folders       []string
	walkErr       error
	installErr    error
	modulesErr    error
	byHand        []string
	installTool   map[string][]string
	installBridge []loaddeclaration.BridgeView
	modified      map[string]bool
	tools         map[string][]string
	files         map[string]string
	links         map[string]string
	declares      map[string]bool
	loads         []string
	reads         map[string]int
	dangling      map[string]bool
	staged        []byte
	putTo         string
	putData       []byte
	putPerm       fs.FileMode
	writes        []string
}

func newWorld() *world {
	return &world{
		locatedPath: filepath.Join(workspace, ".gavel", "gavel.yaml"),
		modified:    map[string]bool{".bazelrc": true},
		tools: map[string][]string{
			"go":     {"golangci-lint", "archtest", "dddcheck"},
			"python": {"ruff", "archtest"},
			"java":   {"pmd"},
		},
	}
}

func (w *world) log(event string) { w.events = append(w.events, event) }

func (w *world) wrote() bool {
	for _, event := range w.events {
		switch event {
		case "write declaration", "copy declaration", "put declaration", "write architecture", "install":
			return true
		}
	}
	return false
}

func (w *world) Locate(_, explicit string) (string, bool) {
	w.explicitSeen = explicit
	if explicit != "" {
		if filepath.IsAbs(explicit) {
			return explicit, w.exists
		}
		return filepath.Join("/where-the-command-runs", explicit), w.exists
	}
	return w.locatedPath, w.exists
}

func (w *world) Write(path string, declared declaration.Declaration) error {
	w.log("write declaration")
	w.writtenTo, w.declaration = path, &declared
	return w.writeErr
}

func (w *world) Copy(source, path string) error {
	w.log("copy declaration")
	w.copiedFrom, w.copiedTo = source, path
	return w.copyErr
}

func (w *world) Execute(_ context.Context, query loaddeclaration.Query) (loaddeclaration.Result, error) {
	w.loadedWith = query
	w.loads = append(w.loads, query.ConfigPath())
	return w.loadResult, w.loadErr
}

func (w *world) Preview(_ tenant.TenantID, project declaredproject.Project) (loaddeclaration.ProjectDraft, error) {
	if err := w.refused[project.Name()]; err != nil {
		return loaddeclaration.ProjectDraft{}, err
	}
	return loaddeclaration.ProjectDraft{Key: project.Key()}, nil
}

type architectureFile struct{ *world }

func (a architectureFile) LoadPolicy(string) (archpolicy.Policy, error) {
	a.policyChecked = true
	if a.policyErr != nil {
		return archpolicy.Policy{}, a.policyErr
	}
	if a.policy == nil {
		return archpolicy.Policy{}, loaddeclaration.ErrNoArchPolicy
	}
	return *a.policy, nil
}

func (a architectureFile) Write(_ string, policy archpolicy.Policy) error {
	a.log("write architecture")
	a.policyWritten = &policy
	return nil
}

type walk struct{ *world }

func (w walk) Folders() iter.Seq[string] { return slices.Values(w.folders) }
func (w walk) Err() error                { return w.walkErr }

type folders struct{ *world }

func (f folders) Walk(string) initworkspace.FolderWalk { return walk(f) }

type installer struct{ *world }

func (i installer) Install(_ string, selection map[string][]string, bridges ...loaddeclaration.BridgeView) (map[string]bool, error) {
	i.log("install")
	i.installTool, i.installBridge = selection, bridges
	return i.modified, i.installErr
}

func (i installer) Check(_ string, selection map[string][]string, _ ...loaddeclaration.BridgeView) error {
	i.log("check")
	i.installTool = selection
	return i.installErr
}

func (i installer) ModulesFor(_ string, selection map[string][]string) ([]string, error) {
	return []string{"module:" + strings.Join(languagesOf(selection), "+")}, i.modulesErr
}

func (i installer) ModulesAtAnotherVersion(string) ([]string, error) {
	return i.byHand, nil
}

func (i installer) Writes(string) []string { return i.writes }

type catalog struct{ *world }

func (c catalog) Catalog(selection map[string][]string) []string {
	return []string{"aspect:" + strings.Join(languagesOf(selection), "+")}
}

func (c catalog) ToolsForLanguage(language string) []string {
	return slices.Clone(c.tools[language])
}

func (w *world) handler() *initworkspace.Handler {
	return initworkspace.NewHandler(initworkspace.Dependencies{
		Files:        w,
		Loader:       w,
		Rules:        w,
		Architecture: architectureFile{w},
		Folders:      folders{w},
		Installer:    installer{w},
		Catalog:      catalog{w},
	})
}

func policyOf(t *testing.T) *archpolicy.Policy {
	t.Helper()
	domain, err := archpolicy.NewLayer("domain", []string{"internal/domain/..."})
	require.NoError(t, err)
	policy, err := archpolicy.NewPolicy([]archpolicy.Layer{domain}, nil, true)
	require.NoError(t, err)
	return &policy
}

func answers(languages ...string) []initworkspace.ProjectAnswer {
	return []initworkspace.ProjectAnswer{{Name: "backend", Pattern: "//backend/...", Languages: languages}}
}

func start(t *testing.T, projects []initworkspace.ProjectAnswer, opts ...initworkspace.Option) initworkspace.Command {
	t.Helper()
	command, err := initworkspace.NewStartCommand(workspace, "my-repo", projects, opts...)
	require.NoError(t, err)
	return command
}

func reapply(t *testing.T, opts ...initworkspace.Option) initworkspace.Command {
	t.Helper()
	command, err := initworkspace.NewReapplyCommand(workspace, "/src/gavel.yaml", opts...)
	require.NoError(t, err)
	return command
}

func ruleKinds(rules []declaredproject.GateRule) []declaredproject.GateKind {
	kinds := make([]declaredproject.GateKind, 0, len(rules))
	for _, rule := range rules {
		kinds = append(kinds, rule.Kind())
	}
	return kinds
}

var goFolders = []string{"internal/domain", "internal/application", "internal/infrastructure"}

func TestStart_ADeclaredWorkspaceIsLeftAloneWithoutOverwriting(t *testing.T) {
	env := newWorld()
	env.exists = true

	result, err := env.handler().Execute(context.Background(), start(t, answers("go")))

	require.NoError(t, err)
	assert.True(t, result.AlreadyDeclared)
	assert.Equal(t, ".gavel/gavel.yaml", result.ConfigPath)
	assert.False(t, env.wrote())
}

func TestStart_OverwritingReplacesADeclaredWorkspace(t *testing.T) {
	env := newWorld()
	env.exists = true
	env.folders = goFolders

	result, err := env.handler().Execute(context.Background(), start(t, answers("go"), initworkspace.Overwriting()))

	require.NoError(t, err)
	assert.False(t, result.AlreadyDeclared)
	assert.Equal(t, "write declaration", env.events[len(env.events)-1])
}

func TestDeclarationAsksTheFileWithTheExplicitPathAsGiven(t *testing.T) {
	env := newWorld()
	env.exists = true

	assert.True(t, env.handler().Declaration(workspace, "").Declared)
	placement := env.handler().Declaration(workspace, "ci/gavel.yaml")
	assert.True(t, placement.Declared)
	assert.Equal(t, "/where-the-command-runs/ci/gavel.yaml", placement.DeclaredAt)
	assert.Equal(t, "/where-the-command-runs/ci/gavel.yaml", placement.WrittenTo)
	assert.Equal(t, "ci/gavel.yaml", env.explicitSeen)

	env.exists = false
	assert.False(t, env.handler().Declaration(workspace, "").Declared)
}

func TestDeclarationNamesTheFileAtTheRootWhenThatIsTheOneThatDeclares(t *testing.T) {
	env := newWorld()
	env.exists = true
	env.locatedPath = rootFile

	placement := env.handler().Declaration(workspace, "")

	assert.True(t, placement.Declared)
	assert.Equal(t, "gavel.yaml", placement.DeclaredAt)
	assert.Equal(t, ".gavel/gavel.yaml", placement.WrittenTo)
}

func TestDeclarationWithoutAFileSaysTheDefaultIsTheOneThatWillBeWritten(t *testing.T) {
	env := newWorld()

	placement := env.handler().Declaration(workspace, "")

	assert.False(t, placement.Declared)
	assert.Equal(t, ".gavel/gavel.yaml", placement.WrittenTo)
}

func TestStart_ADeclaredWorkspaceSaysWhichFileForceWouldOverwrite(t *testing.T) {
	env := newWorld()
	env.exists = true
	env.locatedPath = rootFile

	result, err := env.handler().Execute(context.Background(), start(t, answers("go")))

	require.NoError(t, err)
	assert.Equal(t, "gavel.yaml", result.ConfigPath)
	assert.Equal(t, ".gavel/gavel.yaml", result.WrittenWithForce)
}

func TestStart_AFileAtTheRootDeclaresTheWorkspaceAndIsNamedAsSuch(t *testing.T) {
	env := newWorld()
	env.exists = true
	env.locatedPath = rootFile

	result, err := env.handler().Execute(context.Background(), start(t, answers("go")))

	require.NoError(t, err)
	assert.True(t, result.AlreadyDeclared)
	assert.Equal(t, "gavel.yaml", result.ConfigPath)
	assert.False(t, env.wrote())
}

func TestStart_OverwritingWritesTheDefaultFileNeverTheOneAtTheRoot(t *testing.T) {
	env := newWorld()
	env.exists = true
	env.locatedPath = rootFile
	env.folders = goFolders

	result, err := env.handler().Execute(context.Background(), start(t, answers("go"), initworkspace.Overwriting()))

	require.NoError(t, err)
	assert.Equal(t, "/repo/.gavel/gavel.yaml", env.writtenTo)
	assert.Equal(t, ".gavel/gavel.yaml", result.ConfigPath)
}

func TestStart_WritesWhatInitProposesWithTheLayersThatExist(t *testing.T) {
	env := newWorld()
	env.folders = goFolders

	result, err := env.handler().Execute(context.Background(), start(t, answers("go")))

	require.NoError(t, err)
	assert.Equal(t, []string{"install", "write architecture", "write declaration"}, env.events)
	assert.Equal(t, "/repo/.gavel/gavel.yaml", env.writtenTo)
	projects := env.declaration.Projects().List()
	require.Len(t, projects, 1)
	assert.Equal(t, "my-repo", env.declaration.Name().String())
	assert.Equal(t, "backend", projects[0].Name())
	assert.Equal(t, "//backend/...", projects[0].Pattern().String())
	assert.Equal(t, map[string][]string{"go": {"golangci-lint", "archtest", "dddcheck"}}, projects[0].Plan().Selection())
	assert.Equal(t, []declaredproject.GateKind{declaredproject.KindFindings, declaredproject.KindCoverage, declaredproject.KindArchitectureViolations}, ruleKinds(projects[0].Gate()))
	require.NotNil(t, env.policyWritten)
	assert.Equal(t, initworkspace.ArchitectureCreated, result.Architecture)
	assert.Empty(t, result.WithoutArchitecture)
	assert.Equal(t, map[string][]string{"go": {"golangci-lint", "archtest", "dddcheck"}}, env.installTool)
	assert.Empty(t, env.installBridge)
}

func TestStart_ResultTellsWhatTheUserInterfacePrints(t *testing.T) {
	env := newWorld()
	env.folders = goFolders

	result, err := env.handler().Execute(context.Background(), start(t, answers("go")))

	require.NoError(t, err)
	assert.Equal(t, ".gavel/gavel.yaml", result.ConfigPath)
	assert.Equal(t, "my-repo", result.Name)
	assert.Equal(t, []initworkspace.ProjectSummary{{Name: "backend", Pattern: "//backend/...", Languages: []string{"go"}}}, result.Projects)
	assert.Equal(t, []string{"aspect:go"}, result.Aspects)
	assert.Equal(t, []string{"module:go"}, result.Modules)
	assert.Equal(t, env.modified, result.Modified)
}

func TestStart_AGoodArchitectureFileIsKeptAndArchtestIsSelected(t *testing.T) {
	env := newWorld()
	env.policy = policyOf(t)

	result, err := env.handler().Execute(context.Background(), start(t, answers("go")))

	require.NoError(t, err)
	assert.Equal(t, initworkspace.ArchitectureKept, result.Architecture)
	assert.Nil(t, env.policyWritten)
	assert.NotContains(t, env.events, "write architecture")
	assert.Contains(t, env.declaration.Projects().List()[0].Plan().Selection()["go"], "archtest")
}

func TestStart_AnArchitectureFileThatCannotBeUsedStopsBeforeWritingAnything(t *testing.T) {
	env := newWorld()
	env.policyErr = errors.New("parse architecture config: boom")

	_, err := env.handler().Execute(context.Background(), start(t, answers("go")))

	require.ErrorIs(t, err, initworkspace.ErrUnusableArchitecture)
	assert.Contains(t, err.Error(), "boom")
	assert.False(t, env.wrote())
}

func TestStart_WithoutConventionalFoldersArchtestIsLeftOutAndSaidSo(t *testing.T) {
	env := newWorld()
	env.folders = []string{"cmd/app", "pkg/util"}

	result, err := env.handler().Execute(context.Background(), start(t, answers("go")))

	require.NoError(t, err)
	project := env.declaration.Projects().List()[0]
	assert.Equal(t, map[string][]string{"go": {"golangci-lint"}}, project.Plan().Selection())
	assert.Equal(t, []declaredproject.GateKind{declaredproject.KindFindings, declaredproject.KindCoverage}, ruleKinds(project.Gate()))
	assert.Nil(t, env.policyWritten)
	assert.Equal(t, initworkspace.ArchitectureAbsent, result.Architecture)
	assert.Equal(t, []string{"archtest", "dddcheck"}, result.ToolsLeftOut)
	require.Len(t, result.WithoutArchitecture, 1)
	assert.Equal(t, "go", result.WithoutArchitecture[0].Language)
	assert.Equal(t, []string{"archtest", "dddcheck"}, result.WithoutArchitecture[0].Tools)
	assert.Contains(t, env.events, "install")
}

func TestStart_WithOneConventionalFolderTheReasonSaysWhichOneIsThere(t *testing.T) {
	env := newWorld()
	env.folders = []string{"internal/domain/order", "cmd/app"}

	result, err := env.handler().Execute(context.Background(), start(t, answers("go")))

	require.NoError(t, err)
	require.Len(t, result.WithoutArchitecture, 1)
	unchecked := result.WithoutArchitecture[0]
	assert.Equal(t, []string{"internal/domain/..."}, unchecked.Found)
	assert.Equal(t, "only internal/domain/... of the folders gavel knows is there, and 2 are needed (internal/domain/..., internal/application/..., internal/infrastructure/..., internal/userinterface/...)", unchecked.Reason)
}

func TestStart_WithNoConventionalFolderTheReasonSaysNoneIsThere(t *testing.T) {
	env := newWorld()
	env.folders = []string{"cmd/app"}

	result, err := env.handler().Execute(context.Background(), start(t, answers("go")))

	require.NoError(t, err)
	assert.Empty(t, result.WithoutArchitecture[0].Found)
	assert.Equal(t, "none of the folders gavel knows is there (internal/domain/..., internal/application/..., internal/infrastructure/..., internal/userinterface/...)", result.WithoutArchitecture[0].Reason)
}

func TestReapply_ArchtestWithoutAFileAndWithOneFolderSaysWhichOneIsThere(t *testing.T) {
	env := newWorld()
	env.loadResult = reappliedView(t)
	env.folders = []string{"internal/domain/order"}

	_, err := env.handler().Execute(context.Background(), reapply(t))

	require.ErrorIs(t, err, initworkspace.ErrMissingArchitecture)
	assert.Contains(t, err.Error(), "go: only internal/domain/... of the folders gavel knows is there, and 2 are needed")
}

func TestStart_ArchtestStaysOnlyForTheLanguagesTheFoldersCover(t *testing.T) {
	env := newWorld()
	env.folders = goFolders
	projects := []initworkspace.ProjectAnswer{{Name: "backend", Pattern: "//backend/...", Languages: []string{"go", "python"}}}

	result, err := env.handler().Execute(context.Background(), start(t, projects))

	require.NoError(t, err)
	selection := env.declaration.Projects().List()[0].Plan().Selection()
	assert.Contains(t, selection["go"], "archtest")
	assert.Equal(t, []string{"ruff"}, selection["python"])
	require.Len(t, result.WithoutArchitecture, 1)
	assert.Equal(t, "python", result.WithoutArchitecture[0].Language)
	assert.Equal(t, []string{"archtest"}, result.WithoutArchitecture[0].Tools)
	assert.Equal(t, []string{"archtest"}, result.ToolsLeftOut)
}

func TestStart_ALanguageWhoseOnlyToolsNeedTheFileIsRefusedWithoutIt(t *testing.T) {
	env := newWorld()
	env.tools["ddd"] = []string{"dddcheck"}
	env.folders = []string{"cmd/app"}

	_, err := env.handler().Execute(context.Background(), start(t, answers("ddd")))

	require.ErrorIs(t, err, initworkspace.ErrRefusedProject)
	assert.False(t, env.wrote())
}

func TestStart_AKeptFileKeepsEveryToolThatReadsIt(t *testing.T) {
	env := newWorld()
	env.policy = policyOf(t)

	_, err := env.handler().Execute(context.Background(), start(t, answers("go")))

	require.NoError(t, err)
	assert.Equal(t, []string{"golangci-lint", "archtest", "dddcheck"}, env.declaration.Projects().List()[0].Plan().Selection()["go"])
}

func TestStart_ALanguageWithoutArchtestInTheCatalogIsNotReportedAsUnchecked(t *testing.T) {
	env := newWorld()

	result, err := env.handler().Execute(context.Background(), start(t, answers("java")))

	require.NoError(t, err)
	assert.Empty(t, result.WithoutArchitecture)
	assert.Equal(t, initworkspace.ArchitectureAbsent, result.Architecture)
}

func TestStart_TheLanguagesGoToTheInstallerWithoutRepeats(t *testing.T) {
	env := newWorld()
	projects := []initworkspace.ProjectAnswer{
		{Name: "backend", Pattern: "//backend/...", Languages: []string{"python", "go"}},
		{Name: "tools", Pattern: "//tools/...", Languages: []string{"go", "java"}},
	}

	_, err := env.handler().Execute(context.Background(), start(t, projects))

	require.NoError(t, err)
	assert.Equal(t, []string{"go", "java", "python"}, languagesOf(env.installTool))
}

func TestStart_AProjectTheDomainRefusesStopsBeforeWritingAnything(t *testing.T) {
	cases := map[string]struct {
		projects []initworkspace.ProjectAnswer
		refused  map[string]error
	}{
		"a pattern that is not a Bazel pattern": {
			projects: []initworkspace.ProjectAnswer{{Name: "a", Pattern: "backend", Languages: []string{"go"}}},
		},
		"the same name twice": {
			projects: []initworkspace.ProjectAnswer{
				{Name: "a", Pattern: "//a/...", Languages: []string{"go"}},
				{Name: "A", Pattern: "//b/...", Languages: []string{"go"}},
			},
		},
		"the same pattern twice": {
			projects: []initworkspace.ProjectAnswer{
				{Name: "a", Pattern: "//a/...", Languages: []string{"go"}},
				{Name: "b", Pattern: "//a/...", Languages: []string{"go"}},
			},
		},
		"a project the project context refuses": {
			projects: []initworkspace.ProjectAnswer{{Name: "a", Pattern: "//a/...", Languages: []string{"go"}}},
			refused:  map[string]error{"a": errors.New("name taken")},
		},
		"a language the catalog does not know": {
			projects: []initworkspace.ProjectAnswer{{Name: "a", Pattern: "//a/...", Languages: []string{"cobol"}}},
		},
	}
	for name, scenario := range cases {
		t.Run(name, func(t *testing.T) {
			env := newWorld()
			env.refused = scenario.refused

			_, err := env.handler().Execute(context.Background(), start(t, scenario.projects))

			require.ErrorIs(t, err, initworkspace.ErrRefusedProject)
			assert.False(t, env.wrote())
		})
	}
}

func TestStart_AnUnreadableFolderIsAnErrorOnlyWhenItLeavesALanguageWithoutArchitecture(t *testing.T) {
	failed := newWorld()
	failed.folders = []string{"internal/domain"}
	failed.walkErr = errors.New("permission denied")

	_, err := failed.handler().Execute(context.Background(), start(t, answers("go")))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "permission denied")
	assert.False(t, failed.wrote())

	covered := newWorld()
	covered.folders = goFolders
	covered.walkErr = errors.New("permission denied")

	_, err = covered.handler().Execute(context.Background(), start(t, answers("go")))

	require.NoError(t, err)
}

func TestStart_FailuresOfWritingAndInstallingAreNamed(t *testing.T) {
	written := newWorld()
	written.writeErr = errors.New("disk full")
	_, err := written.handler().Execute(context.Background(), start(t, answers("java")))
	require.ErrorIs(t, err, initworkspace.ErrWriteDeclaration)
	assert.Contains(t, err.Error(), "disk full")

	installing := newWorld()
	installing.modified = nil
	installing.installErr = errors.New("no MODULE.bazel")
	_, err = installing.handler().Execute(context.Background(), start(t, answers("java")))
	require.ErrorIs(t, err, initworkspace.ErrInstallBazelFiles)
	assert.Contains(t, err.Error(), "no MODULE.bazel")
}

func TestStart_AnExplicitRelativePathIsTakenFromWhereTheCommandRuns(t *testing.T) {
	env := newWorld()

	result, err := env.handler().Execute(context.Background(), start(t, answers("java"), initworkspace.WithConfigPath("ci/gavel.yaml")))

	require.NoError(t, err)
	assert.Equal(t, "/where-the-command-runs/ci/gavel.yaml", env.writtenTo)
	assert.Equal(t, "/where-the-command-runs/ci/gavel.yaml", result.ConfigPath)
}

var selectingArchtest = map[string][]string{"go": {"golangci-lint", "archtest"}, "common": {"nocomments"}}

func reappliedWith(t *testing.T, selection map[string][]string) loaddeclaration.Result {
	t.Helper()
	pattern := projecttest.TargetPattern(t, "//backend/...")
	scope, err := projectvo.NewScope(pattern, nil)
	require.NoError(t, err)
	bridge, err := analysisplan.NewBridge("external", "//t:a.bzl%x", ".external.sarif", nil)
	require.NoError(t, err)
	plan, err := analysisplan.NewPlan(scope, selection, []analysisplan.Bridge{bridge}, analysisplan.CoverageOptions{})
	require.NoError(t, err)
	project, err := declaredproject.New("backend", pattern, nil, nil, plan)
	require.NoError(t, err)
	return loaddeclaration.Result{
		ConfigPath:  "/src/gavel.yaml",
		Declaration: workspacetest.Declaration(t, "my-repo", workspacevo.Workspace{}, project),
		View: loaddeclaration.WorkspaceView{
			DeclarationName: "my-repo",
			Projects: []loaddeclaration.ProjectView{{
				Name:          "backend",
				TargetPattern: "//backend/...",
				ToolSelection: selection,
				Bridges:       []loaddeclaration.BridgeView{{Name: "external", Aspect: "//t:a.bzl%x", SARIFSuffix: ".external.sarif"}},
			}},
		},
	}
}

func reappliedView(t *testing.T) loaddeclaration.Result {
	t.Helper()
	return reappliedWith(t, selectingArchtest)
}

func TestReapply_CopiesTheFileInstallsAndWritesTheStarterWhenArchtestIsSelected(t *testing.T) {
	env := newWorld()
	env.exists = true
	env.loadResult = reappliedView(t)
	env.folders = goFolders

	result, err := env.handler().Execute(context.Background(), reapply(t))

	require.NoError(t, err)
	assert.Equal(t, "/src/gavel.yaml", env.loadedWith.ConfigPath())
	assert.Equal(t, []string{"install", "write architecture", "copy declaration"}, env.events)
	assert.Equal(t, "/src/gavel.yaml", env.copiedFrom)
	assert.Equal(t, "/repo/.gavel/gavel.yaml", env.copiedTo)
	assert.Equal(t, []string{"common", "go"}, languagesOf(env.installTool))
	require.Len(t, env.installBridge, 1)
	assert.Equal(t, "external", env.installBridge[0].Name)
	assert.Equal(t, initworkspace.ArchitectureCreated, result.Architecture)
	assert.Equal(t, "my-repo", result.Name)
	assert.Equal(t, []initworkspace.ProjectSummary{{Name: "backend", Pattern: "//backend/...", Languages: []string{"common", "go"}}}, result.Projects)
}

func TestReapply_AFileThatCannotBeLoadedChangesNothing(t *testing.T) {
	env := newWorld()
	env.loadErr = errors.New("load workspace: coverage: min must be at most 100")

	_, err := env.handler().Execute(context.Background(), reapply(t))

	require.ErrorIs(t, err, initworkspace.ErrUnreadableSource)
	assert.Contains(t, err.Error(), "coverage: min must be at most 100")
	assert.False(t, env.wrote())
}

func TestReapply_WritesTheDefaultFileNeverTheOneAtTheRoot(t *testing.T) {
	env := newWorld()
	env.exists = true
	env.locatedPath = rootFile
	env.loadResult = reappliedView(t)
	env.folders = goFolders

	result, err := env.handler().Execute(context.Background(), reapply(t))

	require.NoError(t, err)
	assert.Equal(t, "/repo/.gavel/gavel.yaml", env.copiedTo)
	assert.Equal(t, ".gavel/gavel.yaml", result.ConfigPath)
}

func TestReapply_ArchtestWithoutAFileAndWithoutFoldersIsAnErrorThatSaysWhatToDo(t *testing.T) {
	env := newWorld()
	env.loadResult = reappliedView(t)
	env.folders = []string{"cmd/app"}

	_, err := env.handler().Execute(context.Background(), reapply(t))

	require.ErrorIs(t, err, initworkspace.ErrMissingArchitecture)
	for _, wanted := range []string{`"backend"`, ".gavel/architecture.yml", "archtest", "internal/domain/..."} {
		assert.Contains(t, err.Error(), wanted)
	}
	assert.False(t, env.wrote())
}

func TestReapply_ArchtestNotSelectedWritesNoArchitectureFile(t *testing.T) {
	env := newWorld()
	env.loadResult = reappliedWith(t, map[string][]string{"go": {"golangci-lint"}})
	env.folders = goFolders

	result, err := env.handler().Execute(context.Background(), reapply(t))

	require.NoError(t, err)
	assert.Equal(t, initworkspace.ArchitectureAbsent, result.Architecture)
	assert.Nil(t, env.policyWritten)
	assert.Equal(t, []string{"install", "copy declaration"}, env.events)
}

func TestReapply_AGoodArchitectureFileIsKept(t *testing.T) {
	env := newWorld()
	env.loadResult = reappliedView(t)
	env.policy = policyOf(t)

	result, err := env.handler().Execute(context.Background(), reapply(t))

	require.NoError(t, err)
	assert.Equal(t, initworkspace.ArchitectureKept, result.Architecture)
	assert.Nil(t, env.policyWritten)
}

func TestReapply_AnArchitectureFileThatCannotBeUsedChangesNothing(t *testing.T) {
	env := newWorld()
	env.loadResult = reappliedView(t)
	env.policyErr = errors.New("layers that match no folder of the repository: domain (x/...)")

	_, err := env.handler().Execute(context.Background(), reapply(t))

	require.ErrorIs(t, err, initworkspace.ErrUnusableArchitecture)
	assert.False(t, env.wrote())
}

func TestReapply_TheStarterThatCoversSomeLanguagesIsWrittenAndTheRestIsSaid(t *testing.T) {
	env := newWorld()
	env.loadResult = reappliedWith(t, map[string][]string{"go": {"archtest"}, "python": {"archtest"}})
	env.folders = goFolders

	result, err := env.handler().Execute(context.Background(), reapply(t))

	require.NoError(t, err)
	require.NotNil(t, env.policyWritten)
	require.Len(t, result.WithoutArchitecture, 1)
	assert.Equal(t, "python", result.WithoutArchitecture[0].Language)
	assert.Empty(t, result.ToolsLeftOut)
	assert.Empty(t, result.WithoutArchitecture[0].Tools)
}

func TestReapply_ACopyThatFailsIsNamed(t *testing.T) {
	env := newWorld()
	env.loadResult = reappliedView(t)
	env.policy = policyOf(t)
	env.copyErr = errors.New("disk full")

	_, err := env.handler().Execute(context.Background(), reapply(t))

	require.ErrorIs(t, err, initworkspace.ErrWriteDeclaration)
	assert.Equal(t, []string{"install", "copy declaration"}, env.events)
}

func TestCommandsAreValidatedWhenBuilt(t *testing.T) {
	_, err := initworkspace.NewStartCommand(" ", "n", answers("go"))
	require.ErrorIs(t, err, initworkspace.ErrInvalidCommand)
	_, err = initworkspace.NewStartCommand(workspace, "", answers("go"))
	require.ErrorIs(t, err, initworkspace.ErrInvalidCommand)
	_, err = initworkspace.NewStartCommand(workspace, "n", nil)
	require.ErrorIs(t, err, initworkspace.ErrInvalidCommand)
	_, err = initworkspace.NewStartCommand(workspace, "n", []initworkspace.ProjectAnswer{{Name: " ", Pattern: "//a/...", Languages: []string{"go"}}})
	require.ErrorIs(t, err, initworkspace.ErrInvalidCommand)
	_, err = initworkspace.NewStartCommand(workspace, "n", []initworkspace.ProjectAnswer{{Name: "a", Pattern: "//a/..."}})
	require.ErrorIs(t, err, initworkspace.ErrInvalidCommand)
	_, err = initworkspace.NewReapplyCommand(workspace, "")
	require.ErrorIs(t, err, initworkspace.ErrInvalidCommand)
	_, err = initworkspace.NewReapplyCommand("", "x.yaml")
	require.ErrorIs(t, err, initworkspace.ErrInvalidCommand)
}

func TestReapplyAlwaysOverwrites(t *testing.T) {
	command, err := initworkspace.NewReapplyCommand(workspace, "x.yaml")
	require.NoError(t, err)

	assert.True(t, command.Overwriting())
	assert.Equal(t, "x.yaml", command.Source())
}

func TestNewHandlerPanicsWhenACollaboratorIsMissing(t *testing.T) {
	env := newWorld()
	complete := initworkspace.Dependencies{
		Files: env, Loader: env, Rules: env, Architecture: architectureFile{env},
		Folders: folders{env}, Installer: installer{env}, Catalog: catalog{env},
	}
	breakers := map[string]func(*initworkspace.Dependencies){
		"files":        func(d *initworkspace.Dependencies) { d.Files = nil },
		"loader":       func(d *initworkspace.Dependencies) { d.Loader = nil },
		"rules":        func(d *initworkspace.Dependencies) { d.Rules = nil },
		"architecture": func(d *initworkspace.Dependencies) { d.Architecture = nil },
		"folders":      func(d *initworkspace.Dependencies) { d.Folders = nil },
		"installer":    func(d *initworkspace.Dependencies) { d.Installer = nil },
		"catalog":      func(d *initworkspace.Dependencies) { d.Catalog = nil },
	}
	for name, breaker := range breakers {
		t.Run(name, func(t *testing.T) {
			broken := complete
			breaker(&broken)
			assert.Panics(t, func() { initworkspace.NewHandler(broken) })
		})
	}
	assert.NotPanics(t, func() { initworkspace.NewHandler(complete) })
}

func TestStart_AnArchitectureFileThatCannotBeUsedStopsTheInitEvenWhenNobodySelectsArchtest(t *testing.T) {
	env := newWorld()
	env.policyErr = errors.New("layers that match no folder of the repository: domain (x/...)")

	_, err := env.handler().Execute(context.Background(), start(t, answers("java")))

	require.ErrorIs(t, err, initworkspace.ErrUnusableArchitecture)
	assert.False(t, env.wrote())
}

func TestStart_AGoodArchitectureFileIsKeptEvenWhenNobodySelectsArchtest(t *testing.T) {
	env := newWorld()
	env.policy = policyOf(t)

	result, err := env.handler().Execute(context.Background(), start(t, answers("java")))

	require.NoError(t, err)
	assert.Equal(t, initworkspace.ArchitectureKept, result.Architecture)
	assert.Empty(t, result.WithoutArchitecture)
}

func TestStart_WithoutAFileAndWithoutArchtestThereIsNothingToDoAboutArchitecture(t *testing.T) {
	env := newWorld()

	result, err := env.handler().Execute(context.Background(), start(t, answers("java")))

	require.NoError(t, err)
	assert.Equal(t, initworkspace.ArchitectureAbsent, result.Architecture)
	assert.Nil(t, env.policyWritten)
	assert.Empty(t, result.WithoutArchitecture)
}

func TestReapply_AnArchitectureFileThatCannotBeUsedChangesNothingEvenWhenNobodySelectsArchtest(t *testing.T) {
	env := newWorld()
	env.loadResult = reappliedWith(t, map[string][]string{"go": {"golangci-lint"}})
	env.policyErr = errors.New("layers that match no folder of the repository: domain (x/...)")

	_, err := env.handler().Execute(context.Background(), reapply(t))

	require.ErrorIs(t, err, initworkspace.ErrUnusableArchitecture)
	assert.False(t, env.wrote())
}

func TestReapply_AGoodArchitectureFileIsKeptEvenWhenNobodySelectsArchtest(t *testing.T) {
	env := newWorld()
	env.loadResult = reappliedWith(t, map[string][]string{"go": {"golangci-lint"}})
	env.policy = policyOf(t)

	result, err := env.handler().Execute(context.Background(), reapply(t))

	require.NoError(t, err)
	assert.Equal(t, initworkspace.ArchitectureKept, result.Architecture)
}

func TestStart_AnInstallThatFailsLeavesNoDeclarationNorStarterBehind(t *testing.T) {
	env := newWorld()
	env.folders = goFolders
	env.modified = nil
	env.installErr = errors.New("two bridges with one name")

	_, err := env.handler().Execute(context.Background(), start(t, answers("go")))

	require.ErrorIs(t, err, initworkspace.ErrInstallBazelFiles)
	assert.Equal(t, []string{"install"}, env.events)
}

func TestReapply_AnInstallThatFailsLeavesTheDeclarationUntouched(t *testing.T) {
	env := newWorld()
	env.loadResult = reappliedView(t)
	env.folders = goFolders
	env.modified = nil
	env.installErr = errors.New("two bridges with one name")

	_, err := env.handler().Execute(context.Background(), reapply(t))

	require.ErrorIs(t, err, initworkspace.ErrInstallBazelFiles)
	assert.Equal(t, []string{"install"}, env.events)
}

func TestStart_TheBlanksAroundTheNameAndThePatternOfAProjectAreNotPartOfThem(t *testing.T) {
	env := newWorld()
	projects := []initworkspace.ProjectAnswer{{Name: " backend ", Pattern: " //backend/... ", Languages: []string{"java"}}}

	result, err := env.handler().Execute(context.Background(), start(t, projects))

	require.NoError(t, err)
	declared := env.declaration.Projects().List()[0]
	assert.Equal(t, "backend", declared.Name())
	assert.Equal(t, "//backend/...", declared.Pattern().String())
	assert.Equal(t, initworkspace.ProjectSummary{Name: "backend", Pattern: "//backend/...", Languages: []string{"java"}}, result.Projects[0])
}

func TestReapply_AToolThatReadsTheFileCountsEvenWithoutArchtest(t *testing.T) {
	env := newWorld()
	env.loadResult = reappliedWith(t, map[string][]string{"go": {"golangci-lint", "dddcheck"}})
	env.folders = []string{"cmd/app"}

	_, err := env.handler().Execute(context.Background(), reapply(t))

	require.ErrorIs(t, err, initworkspace.ErrMissingArchitecture)
	assert.Contains(t, err.Error(), `project "backend" selects dddcheck and there is no .gavel/architecture.yml`)
	assert.Contains(t, err.Error(), "or take dddcheck out of its tooling")
	assert.NotContains(t, err.Error(), "archtest")
	assert.False(t, env.wrote())
}

func TestStart_ALanguageTheCatalogDoesNotKnowIsRefusedAsALanguageWithoutTools(t *testing.T) {
	env := newWorld()

	_, err := env.handler().Execute(context.Background(), start(t, []initworkspace.ProjectAnswer{{Name: "a", Pattern: "//a/...", Languages: []string{"cobol"}}}))

	require.ErrorIs(t, err, initworkspace.ErrRefusedProject)
	assert.Contains(t, err.Error(), `language "cobol" must list at least one tool`)
}

func TestStart_AnInstallerThatCannotSayWhichModulesItWroteFailsTheInit(t *testing.T) {
	env := newWorld()
	env.folders = goFolders
	env.modulesErr = errors.New("module files unreadable")

	_, err := env.handler().Execute(context.Background(), start(t, answers("go")))

	require.ErrorIs(t, err, initworkspace.ErrInstallBazelFiles)
	assert.Contains(t, err.Error(), "module files unreadable")
}

func TestStart_TheModulesDeclaredByHandAtAnotherVersionAreInTheResult(t *testing.T) {
	env := newWorld()
	env.folders = goFolders
	env.byHand = []string{"gavel_tools_go 0.8.0 in MODULE.bazel"}

	result, err := env.handler().Execute(context.Background(), start(t, answers("go")))

	require.NoError(t, err)
	assert.Equal(t, []string{"gavel_tools_go 0.8.0 in MODULE.bazel"}, result.ByHand)
}

func languagesOf(selection map[string][]string) []string {
	languages := make([]string, 0, len(selection))
	for language := range selection {
		languages = append(languages, language)
	}
	slices.Sort(languages)
	return languages
}

func TestNewCommand_RefusesAConfigPathGivenEmpty(t *testing.T) {
	for _, path := range []string{"", "  "} {
		_, err := initworkspace.NewReapplyCommand("/repo", "/src/gavel.yaml", initworkspace.WithGivenConfigPath(path))
		require.ErrorIs(t, err, initworkspace.ErrInvalidCommand)
		assert.Contains(t, err.Error(), "config")

		_, err = initworkspace.NewStartCommand("/repo", "n", answers("go"), initworkspace.WithGivenConfigPath(path))
		require.ErrorIs(t, err, initworkspace.ErrInvalidCommand)
		assert.Contains(t, err.Error(), "config")
	}
}

func TestNewCommand_AConfigPathGivenIsCarried(t *testing.T) {
	command, err := initworkspace.NewReapplyCommand("/repo", "/src/gavel.yaml", initworkspace.WithGivenConfigPath("ci/gavel.yaml"))

	require.NoError(t, err)
	assert.Equal(t, "ci/gavel.yaml", command.ConfigPath())
}

func TestRehearse_ChecksWhatInitWouldDoAndWritesNothing(t *testing.T) {
	env := newWorld()
	env.exists = true
	env.loadResult = reappliedView(t)
	env.folders = goFolders

	err := env.handler().Rehearse(context.Background(), workspace, ".gavel/gavel.yaml")

	require.NoError(t, err)
	assert.Equal(t, []string{"check"}, env.events)
	assert.False(t, env.wrote())
	assert.Equal(t, ".gavel/gavel.yaml", env.loadedWith.ConfigPath())
}

func TestRehearse_RefusesForTheSameReasonsAsInitAndStillWritesNothing(t *testing.T) {
	cases := map[string]func(env *world) error{
		"a file that cannot be written": func(env *world) error {
			env.folders = goFolders
			env.installErr = errors.New("write MODULE.bazel: permission denied")
			return initworkspace.ErrInstallBazelFiles
		},
		"an architecture that nothing can propose": func(env *world) error {
			env.folders = []string{"cmd/app"}
			return initworkspace.ErrMissingArchitecture
		},
		"an architecture that cannot be used": func(env *world) error {
			env.policyErr = errors.New("line 1: bad")
			return initworkspace.ErrUnusableArchitecture
		},
	}
	for name, arrange := range cases {
		t.Run(name, func(t *testing.T) {
			env := newWorld()
			env.exists = true
			env.loadResult = reappliedView(t)
			want := arrange(env)

			err := env.handler().Rehearse(context.Background(), workspace, ".gavel/gavel.yaml")

			require.ErrorIs(t, err, want)
			assert.False(t, env.wrote())
		})
	}
}

func TestRehearse_ADeclarationThatCannotBeLoadedIsRefused(t *testing.T) {
	env := newWorld()
	env.loadErr = errors.New("coverage: min must be at most 100")

	err := env.handler().Rehearse(context.Background(), workspace, ".gavel/gavel.yaml")

	require.ErrorIs(t, err, initworkspace.ErrUnreadableSource)
	assert.False(t, env.wrote())
}

func TestRehearse_ADeclarationAnywhereElseIsAskedForWithItsConfig(t *testing.T) {
	env := newWorld()
	env.exists = true
	env.loadResult = reappliedView(t)
	env.folders = goFolders

	require.NoError(t, env.handler().Rehearse(context.Background(), workspace, "ci/gavel.yaml"))

	assert.Equal(t, "ci/gavel.yaml", env.loadedWith.ConfigPath())
	assert.Equal(t, "ci/gavel.yaml", env.explicitSeen)
}
