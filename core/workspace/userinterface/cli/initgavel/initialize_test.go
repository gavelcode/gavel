package initgavel_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"iter"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	gavelspacevo "github.com/usegavel/gavel/core/project/domain/valueobjects/gavelspace"
	"github.com/usegavel/gavel/core/workspace/application/initworkspace"
	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/analysisplan"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/archpolicy"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/declaration"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/declaredproject"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/workspace"
	"github.com/usegavel/gavel/core/workspace/userinterface/cli/initgavel"
)

const (
	fixedWorkspace  = "/repo"
	defaultLocation = "/repo/.gavel/gavel.yaml"
)

type world struct {
	exists       bool
	locatedAt    string
	loadErr      error
	installErr   error
	policy       *archpolicy.Policy
	folders      []string
	asked        []string
	declared     bool
	installCalls int
	changed      map[string]bool
	selection    map[string][]string
	askErr       error
	byHand       []string
	differs      bool
}

func newWorld() *world {
	return &world{selection: map[string][]string{"go": {"golangci-lint", "archtest"}}}
}

func (w *world) Locate(_, explicit string) (string, bool) {
	if explicit != "" {
		return explicit, w.exists
	}
	if w.locatedAt != "" {
		return w.locatedAt, w.exists
	}
	return defaultLocation, w.exists
}
func (w *world) Landing(path string) (string, bool) { return path, false }
func (w *world) Present(path string) bool           { return w.exists && path == defaultLocation }
func (w *world) Read(path string) ([]byte, fs.FileMode, error) {
	if w.differs && path == defaultLocation {
		return []byte("name: declared\n"), 0o644, nil
	}
	return []byte("name: given\n"), 0o644, nil
}
func (w *world) Stage([]byte) (string, func(), error)        { return "/staged/gavel.yaml", func() {}, nil }
func (w *world) Put(string, []byte, fs.FileMode) error       { w.declared = true; return nil }
func (w *world) Reads(string) bool                           { return false }
func (w *world) Write(string, declaration.Declaration) error { w.declared = true; return nil }
func (w *world) Copy(string, string) error                   { w.declared = true; return nil }
func (w *world) Execute(context.Context, loaddeclaration.Query) (loaddeclaration.Result, error) {
	return loaddeclaration.Result{
		Declaration: w.declarationOf(),
		View: loaddeclaration.WorkspaceView{
			DeclarationName: "test-project",
			Projects:        []loaddeclaration.ProjectView{{Name: "api", TargetPattern: "//api/...", ToolSelection: w.selection}},
		},
	}, w.loadErr
}

func (w *world) declarationOf() declaration.Declaration {
	pattern, err := projectvo.NewTargetPattern("//api/...")
	if err != nil {
		panic(err)
	}
	scope, err := projectvo.NewScope(pattern, nil)
	if err != nil {
		panic(err)
	}
	plan, err := analysisplan.NewPlan(scope, w.selection, nil, analysisplan.CoverageOptions{})
	if err != nil {
		panic(err)
	}
	project, err := declaredproject.New("api", pattern, nil, nil, plan)
	if err != nil {
		panic(err)
	}
	projects, err := declaredproject.Projects{}.Add(project)
	if err != nil {
		panic(err)
	}
	name, err := gavelspacevo.NewGavelspaceID("test-project")
	if err != nil {
		panic(err)
	}
	declared, err := declaration.New(name, projects, workspace.Workspace{})
	if err != nil {
		panic(err)
	}
	return declared
}
func (w *world) Preview(tenant.TenantID, declaredproject.Project) (loaddeclaration.ProjectDraft, error) {
	return loaddeclaration.ProjectDraft{}, nil
}

type architecture struct{ *world }

func (a architecture) LoadPolicy(string) (archpolicy.Policy, error) {
	if a.policy == nil {
		return archpolicy.Policy{}, loaddeclaration.ErrNoArchPolicy
	}
	return *a.policy, nil
}
func (a architecture) Write(string, archpolicy.Policy) error { return nil }

type walk struct{ *world }

func (w walk) Folders() iter.Seq[string] { return slices.Values(w.folders) }
func (w walk) Err() error                { return nil }

type folders struct{ *world }

func (f folders) Walk(string) initworkspace.FolderWalk { return walk(f) }

type installer struct{ *world }

func (i installer) Install(string, map[string][]string, ...loaddeclaration.BridgeView) (map[string]bool, error) {
	i.installCalls++
	modified := map[string]bool{".bazelrc": true}
	for name := range i.changed {
		modified[name] = true
	}
	return modified, i.installErr
}

func (i installer) Check(string, map[string][]string, ...loaddeclaration.BridgeView) error {
	return i.installErr
}

func (i installer) Writes(string) []string { return nil }

func (i installer) ModulesAtAnotherVersion(string) ([]string, error) {
	return i.byHand, nil
}

func (installer) ModulesFor(string, map[string][]string) ([]string, error) {
	return []string{"gavel_tools_go"}, nil
}

type catalog struct{}

func (catalog) Catalog(map[string][]string) []string {
	return []string{"golangci_lint_aspect"}
}
func (catalog) ToolsForLanguage(language string) []string {
	if language == "go" {
		return []string{"golangci-lint", "archtest", "dddcheck"}
	}
	return nil
}

type questions struct {
	world *world
	name  string
	projs []initworkspace.ProjectAnswer
}

func (q questions) ProjectName(string) (string, error) {
	q.world.asked = append(q.world.asked, "name")
	return q.name, q.world.askErr
}

func (q questions) Projects() ([]initworkspace.ProjectAnswer, error) {
	q.world.asked = append(q.world.asked, "projects")
	return q.projs, nil
}

func (w *world) handler() *initworkspace.Handler {
	return initworkspace.NewHandler(initworkspace.Dependencies{
		Files: w, Loader: w, Rules: w, Architecture: architecture{w},
		Folders: folders{w}, Installer: installer{w}, Catalog: catalog{},
	})
}

func (w *world) command(resolver initgavel.WorkspaceResolver) *cobra.Command {
	return initgavel.NewCommand(resolver, w.handler(), questions{
		world: w, name: "asked-name",
		projs: []initworkspace.ProjectAnswer{{Name: "backend", Pattern: "//backend/...", Languages: []string{"go"}}},
	})
}

func resolver(path string) initgavel.WorkspaceResolver {
	return func() (string, error) { return path, nil }
}

func execute(t *testing.T, cmd *cobra.Command, args ...string) (string, error) {
	t.Helper()
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return buf.String(), err
}

func goodPolicy(t *testing.T) *archpolicy.Policy {
	t.Helper()
	layer, err := archpolicy.NewLayer("domain", []string{"internal/domain/..."})
	require.NoError(t, err)
	built, err := archpolicy.NewPolicy([]archpolicy.Layer{layer}, nil, true)
	require.NoError(t, err)
	return &built
}

var goFolders = []string{"internal/domain", "internal/application"}

func TestRun_FromConfig(t *testing.T) {
	env := newWorld()
	env.folders = goFolders

	output, err := execute(t, env.command(resolver(fixedWorkspace)), "--from", "/src/gavel.yaml")

	require.NoError(t, err)
	assert.NotContains(t, output, "golangci_lint_binary")
	for _, wanted := range []string{"INIT", "CONFIG", "WRITTEN", "BAZEL", "MODULE", "test-project", "api", "//api/...", "SO ORDERED", "golangci_lint_aspect", "gavel_tools_go", ".bazelrc", "WRITTEN"} {
		assert.Contains(t, output, wanted)
	}
	assert.Empty(t, env.asked)
}

func TestRun_FromAFileThatCannotBeUsedPrintsFailedAndReturnsTheReason(t *testing.T) {
	env := newWorld()
	env.loadErr = errors.New("load workspace: parse gavel config: coverage: min must be at most 100")

	output, err := execute(t, env.command(resolver(fixedWorkspace)), "--from", "/src/gavel.yaml")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "min must be at most 100")
	assert.Contains(t, output, "FAILED")
	assert.NotContains(t, output, "WRITTEN")
	assert.False(t, env.declared)
	assert.Zero(t, env.installCalls)
}

func TestRun_AnInstallFailurePrintsFailed(t *testing.T) {
	env := newWorld()
	env.policy = goodPolicy(t)
	env.installErr = errors.New("install failed")

	output, err := execute(t, env.command(resolver(fixedWorkspace)), "--from", "/src/gavel.yaml")

	require.Error(t, err)
	assert.Contains(t, output, "FAILED")
}

func TestRun_WorkspaceError(t *testing.T) {
	failing := func() (string, error) { return "", errors.New("no workspace") }

	_, err := execute(t, newWorld().command(failing), "--from", "x.yaml")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "no workspace")
}

func TestRun_AnExistingDeclarationIsReportedBeforeAnyQuestion(t *testing.T) {
	env := newWorld()
	env.exists = true

	output, err := execute(t, env.command(resolver(fixedWorkspace)))

	require.NoError(t, err)
	assert.Empty(t, env.asked)
	assert.False(t, env.declared)
	assert.Contains(t, output, "CONFIG")
	assert.Contains(t, output, ".gavel/gavel.yaml")
	assert.NotContains(t, output, "WRITTEN")
}

func TestRun_AskingWritesWhatTheAnswersSay(t *testing.T) {
	env := newWorld()
	env.folders = goFolders

	output, err := execute(t, env.command(resolver(fixedWorkspace)))

	require.NoError(t, err)
	assert.Equal(t, []string{"name", "projects"}, env.asked)
	assert.True(t, env.declared)
	assert.Contains(t, output, "asked-name")
	assert.Contains(t, output, "backend")
	assert.Contains(t, output, "//backend/...")
	assert.Contains(t, output, ".gavel/architecture.yml")
	assert.Contains(t, output, "WRITTEN")
}

func TestRun_ForceAsksAndReplacesADeclaredWorkspace(t *testing.T) {
	env := newWorld()
	env.exists = true
	env.folders = goFolders

	_, err := execute(t, env.command(resolver(fixedWorkspace)), "--force")

	require.NoError(t, err)
	assert.Equal(t, []string{"name", "projects"}, env.asked)
	assert.True(t, env.declared)
}

func TestRun_AKeptArchitectureFileIsPrintedAsKept(t *testing.T) {
	env := newWorld()
	env.policy = goodPolicy(t)

	output, err := execute(t, env.command(resolver(fixedWorkspace)))

	require.NoError(t, err)
	assert.Regexp(t, `architecture\.yml.*KEPT|KEPT.*architecture\.yml`, output)
}

func TestRun_ALanguageWithoutArchitectureIsToldWhatToDo(t *testing.T) {
	env := newWorld()
	env.folders = []string{"cmd/app"}

	output, err := execute(t, env.command(resolver(fixedWorkspace)))

	require.NoError(t, err)
	assert.Contains(t, output, "Architecture is not checked for go: none of the folders gavel knows is there (internal/domain/..., internal/application/..., internal/infrastructure/..., internal/userinterface/...).")
	assert.Equal(t, 1, strings.Count(output, "Describe your layers in .gavel/architecture.yml and add archtest and dddcheck to the tooling of gavel.yaml."))
	assert.NotContains(t, output, "architecture.yml  WRITTEN")
}

func TestRun_ALanguageWithOneKnownFolderSaysWhichOneIsThere(t *testing.T) {
	env := newWorld()
	env.folders = []string{"internal/domain/order", "cmd/app"}

	output, err := execute(t, env.command(resolver(fixedWorkspace)))

	require.NoError(t, err)
	assert.Contains(t, output, "Architecture is not checked for go: only internal/domain/... of the folders gavel knows is there, and 2 are needed (internal/domain/..., internal/application/..., internal/infrastructure/..., internal/userinterface/...).")
	assert.NotContains(t, output, "none of the folders gavel knows is there")
}

func TestRun_ReapplyingNeverTellsToAddToolsThatAreAlreadySelected(t *testing.T) {
	env := newWorld()
	env.selection = map[string][]string{"go": {"golangci-lint", "archtest"}, "python": {"ruff", "archtest"}}
	env.folders = []string{"internal/domain", "internal/application"}

	output, err := execute(t, env.command(resolver(fixedWorkspace)), "--from", "/src/gavel.yaml")

	require.NoError(t, err)
	assert.Contains(t, output, "Architecture is not checked for python")
	assert.Equal(t, 1, strings.Count(output, "Describe its layers in .gavel/architecture.yml."))
	assert.NotContains(t, output, "to the tooling of gavel.yaml")
}

type errWriter struct{}

func (errWriter) Write([]byte) (int, error) { return 0, errors.New("write error") }

type countFailWriter struct{ n, max int }

func (env *countFailWriter) Write(p []byte) (int, error) {
	env.n++
	if env.n > env.max {
		return 0, errors.New("write error")
	}
	return len(p), nil
}

func TestRun_HeaderWriteError(t *testing.T) {
	cmd := newWorld().command(resolver(fixedWorkspace))
	cmd.SetOut(errWriter{})
	cmd.SetArgs([]string{"--from", "x.yaml"})

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write error")
}

func TestRun_WriteErrorsAtEachPoint(t *testing.T) {
	for maxWrites := 1; maxWrites <= 18; maxWrites++ {
		t.Run(fmt.Sprintf("failAfter%d", maxWrites), func(t *testing.T) {
			env := newWorld()
			env.folders = []string{"cmd/app"}
			cmd := env.command(resolver(fixedWorkspace))
			cmd.SetOut(&countFailWriter{max: maxWrites})
			cmd.SetArgs([]string{"--from", "x.yaml"})

			require.Error(t, cmd.Execute())
		})
	}
}

func TestRun_AFailureAndAWriteErrorReturnTheWriteError(t *testing.T) {
	env := newWorld()
	env.loadErr = errors.New("boom")
	cmd := env.command(resolver(fixedWorkspace))
	cmd.SetOut(&countFailWriter{max: 3})
	cmd.SetArgs([]string{"--from", "x.yaml"})

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write error")
}

func TestNewCommand_HelpOnlyMentionsRealFlags(t *testing.T) {
	cmd := newWorld().command(resolver(fixedWorkspace))

	help := cmd.Long + "\n" + cmd.Example
	for _, token := range regexp.MustCompile(`--[a-z][a-z-]*`).FindAllString(help, -1) {
		name := strings.TrimPrefix(token, "--")
		assert.NotNilf(t, cmd.Flags().Lookup(name), "help text references %s but no such flag is registered", token)
	}
}

func TestNewCommandPanicsWithoutItsCollaborators(t *testing.T) {
	env := newWorld()
	assert.Panics(t, func() { initgavel.NewCommand(resolver(fixedWorkspace), nil, questions{world: env}) })
	assert.Panics(t, func() { initgavel.NewCommand(resolver(fixedWorkspace), env.handler(), nil) })
}

func TestRun_AnEmptyFromIsRefusedInsteadOfStartingTheQuestions(t *testing.T) {
	env := newWorld()

	_, err := execute(t, env.command(resolver(fixedWorkspace)), "--from", "")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "--from needs the path of the gavel.yaml to re-apply")
	assert.Empty(t, env.asked)
}

func TestRun_EveryFileInstallChangedIsPrintedWithItsName(t *testing.T) {
	for _, name := range []string{"BUILD", "BUILD.bazel"} {
		env := newWorld()
		env.changed = map[string]bool{name: true}

		output, err := execute(t, env.command(resolver(fixedWorkspace)))

		require.NoError(t, err)
		assert.Regexp(t, name+`\s+▌\s+WRITTEN`, output)
	}
}

func TestRun_AFileInstallLeftAloneIsNotPrinted(t *testing.T) {
	env := newWorld()

	output, err := execute(t, env.command(resolver(fixedWorkspace)))

	require.NoError(t, err)
	assert.NotContains(t, output, "BUILD")
}

func TestRun_AnExistingDeclarationAtTheRootSaysWhichFileForceWrites(t *testing.T) {
	env := newWorld()
	env.exists = true
	env.locatedAt = "/repo/gavel.yaml"

	output, err := execute(t, env.command(resolver(fixedWorkspace)))

	require.NoError(t, err)
	assert.Contains(t, output, "Config already exists: gavel.yaml")
	assert.Contains(t, output, "--force writes .gavel/gavel.yaml, not gavel.yaml")
	assert.Contains(t, output, "--config=gavel.yaml")
}

func TestRun_AnExistingDeclarationThatForceWritesIsSaidToBeOverwritten(t *testing.T) {
	env := newWorld()
	env.exists = true

	output, err := execute(t, env.command(resolver(fixedWorkspace)))

	require.NoError(t, err)
	assert.Contains(t, output, "Use --force to overwrite .gavel/gavel.yaml.")
}

func TestRun_AnExistingDeclarationNamedWithConfigIsTheOneForceWrites(t *testing.T) {
	env := newWorld()
	env.exists = true

	output, err := execute(t, env.command(resolver(fixedWorkspace)), "--config", "ci/gavel.yaml")

	require.NoError(t, err)
	assert.Contains(t, output, "Use --force to overwrite ci/gavel.yaml.")
}

func TestRun_WithoutATerminalSaysItNeedsAnswersAndHowToGiveThemWithoutAsking(t *testing.T) {
	env := newWorld()
	env.askErr = errors.New("could not open a new TTY: open /dev/tty: device not configured")

	_, err := execute(t, env.command(resolver(fixedWorkspace)))

	require.Error(t, err)
	assert.NotContains(t, err.Error(), "huh")
	assert.NotContains(t, err.Error(), "TTY")
	assert.Contains(t, err.Error(), "no terminal")
	assert.Contains(t, err.Error(), "gavel init --from=")
}

func TestRun_AnotherFailureOfTheQuestionsIsNotSaidToBeAMissingTerminal(t *testing.T) {
	env := newWorld()
	env.askErr = errors.New("user aborted")

	_, err := execute(t, env.command(resolver(fixedWorkspace)))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "user aborted")
	assert.NotContains(t, err.Error(), "no terminal")
}

func TestRun_AnExistingDeclarationSaysWhichCommandRepairsTheBazelFiles(t *testing.T) {
	cases := map[string]struct {
		located string
		args    []string
		want    string
	}{
		"default":         {located: "/repo/.gavel/gavel.yaml", want: "gavel init --from=.gavel/gavel.yaml"},
		"at the root":     {located: "/repo/gavel.yaml", want: "gavel init --from=gavel.yaml --config=gavel.yaml"},
		"named by config": {located: "/repo/ci/gavel.yaml", args: []string{"--config", "ci/gavel.yaml"}, want: "gavel init --from=ci/gavel.yaml --config=ci/gavel.yaml"},
	}
	for name, each := range cases {
		t.Run(name, func(t *testing.T) {
			env := newWorld()
			env.exists = true
			env.locatedAt = each.located

			output, err := execute(t, env.command(resolver(fixedWorkspace)), each.args...)

			require.NoError(t, err)
			assert.Contains(t, output, "To install the Bazel files again, run "+each.want)
		})
	}
}

func TestRun_TheModulesDeclaredByHandAtAnotherVersionAreSaidAndLeftAlone(t *testing.T) {
	env := newWorld()
	env.byHand = []string{"gavel_tools_go 0.8.0 in MODULE.bazel"}
	env.folders = goFolders

	output, err := execute(t, env.command(resolver(fixedWorkspace)), "--from", "x.yaml")

	require.NoError(t, err)
	assert.Contains(t, output, "gavel_tools_go 0.8.0 in MODULE.bazel")
	assert.Contains(t, output, "declared by hand")
	assert.Contains(t, output, "gavel init leaves it alone")
}

func TestRun_AnEmptyConfigIsRefusedAndNothingIsWritten(t *testing.T) {
	env := newWorld()
	env.exists = true

	_, err := execute(t, env.command(resolver(fixedWorkspace)), "--from", "/src/gavel.yaml", "--config", "")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "config path was given empty")
	assert.False(t, env.declared)
	assert.Zero(t, env.installCalls)
}

func TestRun_KeepDeclarationRefusesADeclarationThatDiffersAndWritesNothing(t *testing.T) {
	env := newWorld()
	env.exists = true
	env.differs = true

	_, err := execute(t, env.command(resolver(fixedWorkspace)), "--from", "/src/gavel.yaml", "--keep-declaration")

	require.ErrorIs(t, err, initworkspace.ErrDeclarationKept)
	assert.Contains(t, err.Error(), "a person changes it")
	assert.False(t, env.declared)
	assert.Zero(t, env.installCalls)
}

func TestRun_KeepDeclarationInstallsTheDeclarationThatIsAlreadyThere(t *testing.T) {
	env := newWorld()
	env.exists = true
	env.folders = goFolders

	output, err := execute(t, env.command(resolver(fixedWorkspace)), "--from", "/src/gavel.yaml", "--keep-declaration")

	require.NoError(t, err)
	assert.Contains(t, output, "SO ORDERED")
	assert.False(t, env.declared, "the declaration that is there is not written again")
	assert.Positive(t, env.installCalls)
}

func TestRun_WithoutKeepDeclarationAPersonStillChangesTheDeclaration(t *testing.T) {
	env := newWorld()
	env.exists = true
	env.differs = true
	env.folders = goFolders

	_, err := execute(t, env.command(resolver(fixedWorkspace)), "--from", "/src/gavel.yaml")

	require.NoError(t, err)
	assert.True(t, env.declared)
}

func TestRun_KeepDeclarationWithoutFromIsRefusedBeforeAnyQuestion(t *testing.T) {
	env := newWorld()

	_, err := execute(t, env.command(resolver(fixedWorkspace)), "--keep-declaration")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "--keep-declaration needs --from")
	assert.Empty(t, env.asked)
	assert.False(t, env.declared)
}
