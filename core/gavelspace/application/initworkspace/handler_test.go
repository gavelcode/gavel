package initworkspace_test

import (
	"context"
	"errors"
	"iter"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/application/initworkspace"
	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/archpolicy"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaredproject"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

const workspace = "/repo"

type world struct {
	events []string

	locatedPath   string
	exists        bool
	explicitSeen  string
	declaration   *loadgavelspace.Declaration
	writtenTo     string
	copiedFrom    string
	copiedTo      string
	writeErr      error
	copyErr       error
	loadResult    loadgavelspace.Result
	loadErr       error
	loadedWith    loadgavelspace.Query
	refused       map[string]error
	policy        *archpolicy.Policy
	policyErr     error
	policyChecked bool
	policyWritten *archpolicy.Policy
	folders       []string
	walkErr       error
	installErr    error
	installTool   []string
	installBridge []loadgavelspace.BridgeView
	modified      map[string]bool
	tools         map[string][]string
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
		case "write declaration", "copy declaration", "write architecture", "install":
			return true
		}
	}
	return false
}

func (w *world) Locate(_, explicit string) (string, bool) {
	w.explicitSeen = explicit
	if explicit != "" {
		return explicit, w.exists
	}
	return w.locatedPath, w.exists
}

func (w *world) Write(path string, declaration loadgavelspace.Declaration) error {
	w.log("write declaration")
	w.writtenTo, w.declaration = path, &declaration
	return w.writeErr
}

func (w *world) Copy(source, path string) error {
	w.log("copy declaration")
	w.copiedFrom, w.copiedTo = source, path
	return w.copyErr
}

func (w *world) Execute(_ context.Context, query loadgavelspace.Query) (loadgavelspace.Result, error) {
	w.loadedWith = query
	return w.loadResult, w.loadErr
}

func (w *world) Preview(_ tenant.TenantID, project declaredproject.Project) (loadgavelspace.ProjectDraft, error) {
	if err := w.refused[project.Name()]; err != nil {
		return loadgavelspace.ProjectDraft{}, err
	}
	return loadgavelspace.ProjectDraft{Key: project.Key()}, nil
}

type architectureFile struct{ *world }

func (a architectureFile) LoadPolicy(string) (archpolicy.Policy, error) {
	a.world.policyChecked = true
	if a.world.policyErr != nil {
		return archpolicy.Policy{}, a.world.policyErr
	}
	if a.world.policy == nil {
		return archpolicy.Policy{}, loadgavelspace.ErrNoArchPolicy
	}
	return *a.world.policy, nil
}

func (a architectureFile) Write(_ string, policy archpolicy.Policy) error {
	a.world.log("write architecture")
	a.world.policyWritten = &policy
	return nil
}

type walk struct{ *world }

func (w walk) Folders() iter.Seq[string] { return slices.Values(w.world.folders) }
func (w walk) Err() error                { return w.world.walkErr }

type folders struct{ *world }

func (f folders) Walk(string) initworkspace.FolderWalk { return walk{f.world} }

type installer struct{ *world }

func (i installer) Install(_ string, tooling []string, bridges ...loadgavelspace.BridgeView) (map[string]bool, error) {
	i.world.log("install")
	i.world.installTool, i.world.installBridge = tooling, bridges
	return i.world.modified, i.world.installErr
}

type catalog struct{ *world }

func (c catalog) Catalog(tooling []string) ([]string, []string) {
	return []string{"aspect:" + strings.Join(tooling, "+")}, []string{"binary:" + strings.Join(tooling, "+")}
}

func (c catalog) ToolsForLanguage(language string) []string {
	return slices.Clone(c.world.tools[language])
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
	w := newWorld()
	w.exists = true

	result, err := w.handler().Execute(context.Background(), start(t, answers("go")))

	require.NoError(t, err)
	assert.True(t, result.AlreadyDeclared)
	assert.Equal(t, ".gavel/gavel.yaml", result.ConfigPath)
	assert.False(t, w.wrote())
	assert.False(t, w.policyChecked)
}

func TestStart_OverwritingReplacesADeclaredWorkspace(t *testing.T) {
	w := newWorld()
	w.exists = true
	w.folders = goFolders

	result, err := w.handler().Execute(context.Background(), start(t, answers("go"), initworkspace.Overwriting()))

	require.NoError(t, err)
	assert.False(t, result.AlreadyDeclared)
	assert.Equal(t, "write declaration", w.events[0])
}

func TestIsDeclaredAsksTheFileWithTheExplicitPathMadeAbsolute(t *testing.T) {
	w := newWorld()
	w.exists = true

	assert.True(t, w.handler().IsDeclared(workspace, ""))
	assert.True(t, w.handler().IsDeclared(workspace, "ci/gavel.yaml"))
	assert.Equal(t, "/repo/ci/gavel.yaml", w.explicitSeen)

	w.exists = false
	assert.False(t, w.handler().IsDeclared(workspace, ""))
}

func TestStart_WritesWhatInitProposesWithTheLayersThatExist(t *testing.T) {
	w := newWorld()
	w.folders = goFolders

	result, err := w.handler().Execute(context.Background(), start(t, answers("go")))

	require.NoError(t, err)
	assert.Equal(t, []string{"write declaration", "write architecture", "install"}, w.events)
	assert.Equal(t, "/repo/.gavel/gavel.yaml", w.writtenTo)
	projects := w.declaration.Projects.List()
	require.Len(t, projects, 1)
	assert.Equal(t, "my-repo", w.declaration.Name.String())
	assert.Equal(t, "backend", projects[0].Name())
	assert.Equal(t, "//backend/...", projects[0].Pattern().String())
	assert.Equal(t, map[string][]string{"go": {"golangci-lint", "archtest", "dddcheck"}}, projects[0].Plan().Selection())
	assert.Equal(t, []declaredproject.GateKind{declaredproject.KindFindings, declaredproject.KindCoverage, declaredproject.KindArchitectureViolations}, ruleKinds(projects[0].Gate()))
	assert.Equal(t, tenant.LocalTenantID, w.declaration.TenantID)
	require.NotNil(t, w.policyWritten)
	assert.Equal(t, initworkspace.ArchitectureCreated, result.Architecture)
	assert.Empty(t, result.WithoutArchitecture)
	assert.Equal(t, []string{"go"}, w.installTool)
	assert.Empty(t, w.installBridge)
}

func TestStart_ResultTellsWhatTheUserInterfacePrints(t *testing.T) {
	w := newWorld()
	w.folders = goFolders

	result, err := w.handler().Execute(context.Background(), start(t, answers("go")))

	require.NoError(t, err)
	assert.Equal(t, ".gavel/gavel.yaml", result.ConfigPath)
	assert.Equal(t, "my-repo", result.Name)
	assert.Equal(t, []initworkspace.ProjectSummary{{Name: "backend", Pattern: "//backend/...", Languages: []string{"go"}}}, result.Projects)
	assert.Equal(t, []string{"aspect:go"}, result.Aspects)
	assert.Equal(t, []string{"binary:go"}, result.Binaries)
	assert.Equal(t, w.modified, result.Modified)
}

func TestStart_AGoodArchitectureFileIsKeptAndArchtestIsSelected(t *testing.T) {
	w := newWorld()
	w.policy = policyOf(t)

	result, err := w.handler().Execute(context.Background(), start(t, answers("go")))

	require.NoError(t, err)
	assert.Equal(t, initworkspace.ArchitectureKept, result.Architecture)
	assert.Nil(t, w.policyWritten)
	assert.NotContains(t, w.events, "write architecture")
	assert.Contains(t, w.declaration.Projects.List()[0].Plan().Selection()["go"], "archtest")
}

func TestStart_AnArchitectureFileThatCannotBeUsedStopsBeforeWritingAnything(t *testing.T) {
	w := newWorld()
	w.policyErr = errors.New("parse architecture config: boom")

	_, err := w.handler().Execute(context.Background(), start(t, answers("go")))

	require.ErrorIs(t, err, initworkspace.ErrUnusableArchitecture)
	assert.Contains(t, err.Error(), "boom")
	assert.False(t, w.wrote())
}

func TestStart_WithoutConventionalFoldersArchtestIsLeftOutAndSaidSo(t *testing.T) {
	w := newWorld()
	w.folders = []string{"cmd/app", "pkg/util"}

	result, err := w.handler().Execute(context.Background(), start(t, answers("go")))

	require.NoError(t, err)
	project := w.declaration.Projects.List()[0]
	assert.Equal(t, map[string][]string{"go": {"golangci-lint", "dddcheck"}}, project.Plan().Selection())
	assert.Equal(t, []declaredproject.GateKind{declaredproject.KindFindings, declaredproject.KindCoverage}, ruleKinds(project.Gate()))
	assert.Nil(t, w.policyWritten)
	assert.Equal(t, initworkspace.ArchitectureAbsent, result.Architecture)
	require.Len(t, result.WithoutArchitecture, 1)
	assert.Equal(t, "go", result.WithoutArchitecture[0].Language)
	assert.Equal(t, archpolicy.ConventionalFolders("go"), result.WithoutArchitecture[0].Folders)
	assert.Contains(t, w.events, "install")
}

func TestStart_ArchtestStaysOnlyForTheLanguagesTheFoldersCover(t *testing.T) {
	w := newWorld()
	w.folders = goFolders
	projects := []initworkspace.ProjectAnswer{{Name: "backend", Pattern: "//backend/...", Languages: []string{"go", "python"}}}

	result, err := w.handler().Execute(context.Background(), start(t, projects))

	require.NoError(t, err)
	selection := w.declaration.Projects.List()[0].Plan().Selection()
	assert.Contains(t, selection["go"], "archtest")
	assert.Equal(t, []string{"ruff"}, selection["python"])
	require.Len(t, result.WithoutArchitecture, 1)
	assert.Equal(t, "python", result.WithoutArchitecture[0].Language)
}

func TestStart_ALanguageWithoutArchtestInTheCatalogIsNotReportedAsUnchecked(t *testing.T) {
	w := newWorld()

	result, err := w.handler().Execute(context.Background(), start(t, answers("java")))

	require.NoError(t, err)
	assert.Empty(t, result.WithoutArchitecture)
	assert.Equal(t, initworkspace.ArchitectureAbsent, result.Architecture)
	assert.False(t, w.policyChecked)
}

func TestStart_TheLanguagesGoToTheInstallerInTheOrderAnsweredWithoutRepeats(t *testing.T) {
	w := newWorld()
	projects := []initworkspace.ProjectAnswer{
		{Name: "backend", Pattern: "//backend/...", Languages: []string{"python", "go"}},
		{Name: "tools", Pattern: "//tools/...", Languages: []string{"go", "java"}},
	}

	_, err := w.handler().Execute(context.Background(), start(t, projects))

	require.NoError(t, err)
	assert.Equal(t, []string{"python", "go", "java"}, w.installTool)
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
			w := newWorld()
			w.refused = scenario.refused

			_, err := w.handler().Execute(context.Background(), start(t, scenario.projects))

			require.ErrorIs(t, err, initworkspace.ErrRefusedProject)
			assert.False(t, w.wrote())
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

func TestStart_AnExplicitRelativePathIsTakenFromTheWorkspace(t *testing.T) {
	w := newWorld()

	result, err := w.handler().Execute(context.Background(), start(t, answers("java"), initworkspace.WithConfigPath("ci/gavel.yaml")))

	require.NoError(t, err)
	assert.Equal(t, "/repo/ci/gavel.yaml", w.writtenTo)
	assert.Equal(t, "ci/gavel.yaml", result.ConfigPath)
}

func reappliedView() loadgavelspace.Result {
	return loadgavelspace.Result{
		ConfigPath: "/src/gavel.yaml",
		View: loadgavelspace.WorkspaceView{
			GavelspaceName: "my-repo",
			Projects: []loadgavelspace.ProjectView{{
				Name:          "backend",
				TargetPattern: "//backend/...",
				ToolSelection: map[string][]string{"go": {"golangci-lint", "archtest"}, "common": {"nocomments"}},
				Bridges:       []loadgavelspace.BridgeView{{Name: "external", Aspect: "//t:a.bzl%x", SARIFSuffix: ".sarif"}},
			}},
		},
	}
}

func TestReapply_CopiesTheFileInstallsAndWritesTheStarterWhenArchtestIsSelected(t *testing.T) {
	w := newWorld()
	w.exists = true
	w.loadResult = reappliedView()
	w.folders = goFolders

	result, err := w.handler().Execute(context.Background(), reapply(t))

	require.NoError(t, err)
	assert.Equal(t, "/src/gavel.yaml", w.loadedWith.ConfigPath())
	assert.Equal(t, []string{"copy declaration", "write architecture", "install"}, w.events)
	assert.Equal(t, "/src/gavel.yaml", w.copiedFrom)
	assert.Equal(t, "/repo/.gavel/gavel.yaml", w.copiedTo)
	assert.Equal(t, []string{"common", "go"}, w.installTool)
	require.Len(t, w.installBridge, 1)
	assert.Equal(t, "external", w.installBridge[0].Name)
	assert.Equal(t, initworkspace.ArchitectureCreated, result.Architecture)
	assert.Equal(t, "my-repo", result.Name)
	assert.Equal(t, []initworkspace.ProjectSummary{{Name: "backend", Pattern: "//backend/...", Languages: []string{"common", "go"}}}, result.Projects)
}

func TestReapply_AFileThatCannotBeLoadedChangesNothing(t *testing.T) {
	w := newWorld()
	w.loadErr = errors.New("load workspace: coverage: min must be at most 100")

	_, err := w.handler().Execute(context.Background(), reapply(t))

	require.ErrorIs(t, err, initworkspace.ErrUnreadableSource)
	assert.Contains(t, err.Error(), "coverage: min must be at most 100")
	assert.False(t, w.wrote())
}

func TestReapply_ArchtestWithoutAFileAndWithoutFoldersIsAnErrorThatSaysWhatToDo(t *testing.T) {
	w := newWorld()
	w.loadResult = reappliedView()
	w.folders = []string{"cmd/app"}

	_, err := w.handler().Execute(context.Background(), reapply(t))

	require.ErrorIs(t, err, initworkspace.ErrMissingArchitecture)
	for _, wanted := range []string{`"backend"`, ".gavel/architecture.yml", "archtest", "internal/domain/..."} {
		assert.Contains(t, err.Error(), wanted)
	}
	assert.False(t, w.wrote())
}

func TestReapply_ArchtestNotSelectedWritesNoArchitectureFile(t *testing.T) {
	w := newWorld()
	view := reappliedView()
	view.View.Projects[0].ToolSelection = map[string][]string{"go": {"golangci-lint"}}
	w.loadResult = view
	w.folders = goFolders

	result, err := w.handler().Execute(context.Background(), reapply(t))

	require.NoError(t, err)
	assert.Equal(t, initworkspace.ArchitectureAbsent, result.Architecture)
	assert.Nil(t, w.policyWritten)
	assert.False(t, w.policyChecked)
	assert.Equal(t, []string{"copy declaration", "install"}, w.events)
}

func TestReapply_AGoodArchitectureFileIsKept(t *testing.T) {
	w := newWorld()
	w.loadResult = reappliedView()
	w.policy = policyOf(t)

	result, err := w.handler().Execute(context.Background(), reapply(t))

	require.NoError(t, err)
	assert.Equal(t, initworkspace.ArchitectureKept, result.Architecture)
	assert.Nil(t, w.policyWritten)
}

func TestReapply_AnArchitectureFileThatCannotBeUsedChangesNothing(t *testing.T) {
	w := newWorld()
	w.loadResult = reappliedView()
	w.policyErr = errors.New("layers that match no folder of the repository: domain (x/...)")

	_, err := w.handler().Execute(context.Background(), reapply(t))

	require.ErrorIs(t, err, initworkspace.ErrUnusableArchitecture)
	assert.False(t, w.wrote())
}

func TestReapply_TheStarterThatCoversSomeLanguagesIsWrittenAndTheRestIsSaid(t *testing.T) {
	w := newWorld()
	view := reappliedView()
	view.View.Projects[0].ToolSelection = map[string][]string{"go": {"archtest"}, "python": {"archtest"}}
	w.loadResult = view
	w.folders = goFolders

	result, err := w.handler().Execute(context.Background(), reapply(t))

	require.NoError(t, err)
	require.NotNil(t, w.policyWritten)
	require.Len(t, result.WithoutArchitecture, 1)
	assert.Equal(t, "python", result.WithoutArchitecture[0].Language)
}

func TestReapply_ACopyThatFailsIsNamed(t *testing.T) {
	w := newWorld()
	w.loadResult = reappliedView()
	w.policy = policyOf(t)
	w.copyErr = errors.New("disk full")

	_, err := w.handler().Execute(context.Background(), reapply(t))

	require.ErrorIs(t, err, initworkspace.ErrWriteDeclaration)
	assert.NotContains(t, w.events, "install")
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
	w := newWorld()
	complete := initworkspace.Dependencies{
		Files: w, Loader: w, Rules: w, Architecture: architectureFile{w},
		Folders: folders{w}, Installer: installer{w}, Catalog: catalog{w},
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
