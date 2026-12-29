package moduledeps_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/moduledeps"
)

func workspaceWith(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		path := filepath.Join(root, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	}
	return root
}

func detected(t *testing.T, root string) map[string]bool {
	t.Helper()
	deps, err := moduledeps.Detect(root)
	require.NoError(t, err)
	return deps
}

func TestDetect_SingleLineBazelDep(t *testing.T) {
	root := workspaceWith(t, map[string]string{"MODULE.bazel": `
module(name = "app")
bazel_dep(name = "rules_rs", version = "0.2.4")
bazel_dep(name = "rules_go", version = "0.50.0", repo_name = "io_bazel_rules_go")
`})

	deps, err := moduledeps.Detect(root)
	require.NoError(t, err)

	assert.True(t, deps["rules_rs"])
	assert.True(t, deps["rules_go"])
	assert.False(t, deps["app"], "module() is not a dependency")
}

func TestDetect_MultiLineBazelDep(t *testing.T) {
	root := workspaceWith(t, map[string]string{"MODULE.bazel": "bazel_dep(\n    name = \"rules_rs\",\n    version = \"0.2.4\",\n    dev_dependency = True,\n)\n"})

	assert.True(t, detected(t, root)["rules_rs"])
}

func TestDetect_IgnoresComments(t *testing.T) {
	root := workspaceWith(t, map[string]string{"MODULE.bazel": `
# bazel_dep(name = "rules_rs", version = "1")
bazel_dep(name = "rules_rust", version = "1") # bazel_dep(name = "rules_rs", version = "1")
bazel_dep(
    # name = "rules_rs",
    name = "rules_java",
    version = "1",
)
`})

	deps, err := moduledeps.Detect(root)
	require.NoError(t, err)

	assert.False(t, deps["rules_rs"])
	assert.True(t, deps["rules_rust"])
	assert.True(t, deps["rules_java"])
}

func TestDetect_HashInsideStringIsNotAComment(t *testing.T) {
	root := workspaceWith(t, map[string]string{"MODULE.bazel": `bazel_dep(name = "rules_rs", version = "1#x")` + "\n"})

	assert.True(t, detected(t, root)["rules_rs"])
}

func TestDetect_FollowsIncludedFiles(t *testing.T) {
	root := workspaceWith(t, map[string]string{
		"MODULE.bazel":           `include("//:deps/rust.MODULE.bazel")` + "\n",
		"deps/rust.MODULE.bazel": `bazel_dep(name = "rules_rs", version = "1")` + "\n" + `include("//:deps/rust.MODULE.bazel")` + "\n",
	})

	assert.True(t, detected(t, root)["rules_rs"], "includes are followed, and include cycles terminate")
}

func TestDetect_MissingModuleFileYieldsNoDeps(t *testing.T) {
	assert.Empty(t, detected(t, t.TempDir()))
}

func TestDetect_AModuleFileThatCannotBeReadIsAnErrorNotAnEmptyModule(t *testing.T) {
	root := workspaceWith(t, map[string]string{"MODULE.bazel/inside": "x"})

	deps, err := moduledeps.Detect(root)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "MODULE.bazel")
	assert.Nil(t, deps)
}

func TestDetect_AnIncludedFileThatCannotBeReadIsAnError(t *testing.T) {
	root := workspaceWith(t, map[string]string{
		"MODULE.bazel":                  `include("//:deps/rust.MODULE.bazel")` + "\n",
		"deps/rust.MODULE.bazel/inside": "x",
	})

	_, err := moduledeps.Detect(root)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "rust.MODULE.bazel")
}

func TestDetect_AnIncludedFileThatDoesNotExistIsNotAnError(t *testing.T) {
	root := workspaceWith(t, map[string]string{
		"MODULE.bazel": `bazel_dep(name = "rules_rs", version = "1")` + "\n" + `include("//:deps/gone.MODULE.bazel")` + "\n",
	})

	assert.True(t, detected(t, root)["rules_rs"])
}

func TestDeclarations_SaysInWhichFileEachModuleIsDeclared(t *testing.T) {
	root := workspaceWith(t, map[string]string{
		"MODULE.bazel":           `bazel_dep(name = "rules_go", version = "1")` + "\n" + `include("//:deps/rust.MODULE.bazel")` + "\n",
		"deps/rust.MODULE.bazel": `bazel_dep(name = "rules_rs", version = "1")` + "\n",
	})

	declarations, err := moduledeps.Declarations(root)

	require.NoError(t, err)
	assert.Equal(t, []string{"MODULE.bazel"}, declarations["rules_go"])
	assert.Equal(t, []string{"deps/rust.MODULE.bazel"}, declarations["rules_rs"])
}

func TestDeclarations_ListsEveryDeclarationOfAModuleDeclaredMoreThanOnce(t *testing.T) {
	root := workspaceWith(t, map[string]string{
		"MODULE.bazel": `bazel_dep(name = "rules_go", version = "1")` + "\n" +
			`bazel_dep(name = "rules_go", version = "2")` + "\n" +
			`include("//:deps/go.MODULE.bazel")` + "\n",
		"deps/go.MODULE.bazel": `bazel_dep(name = "rules_go", version = "1")` + "\n",
	})

	declarations, err := moduledeps.Declarations(root)

	require.NoError(t, err)
	assert.Equal(t, []string{"MODULE.bazel", "MODULE.bazel", "deps/go.MODULE.bazel"}, declarations["rules_go"])
}

func TestDeclarations_AModuleFileThatCannotBeReadIsAnError(t *testing.T) {
	root := workspaceWith(t, map[string]string{"MODULE.bazel/inside": "x"})

	declarations, err := moduledeps.Declarations(root)

	require.Error(t, err)
	assert.Nil(t, declarations)
}

func TestDetect_SingleQuotedNames(t *testing.T) {
	root := workspaceWith(t, map[string]string{"MODULE.bazel": "bazel_dep(name = 'rules_rs', version = '1')\n"})

	assert.True(t, detected(t, root)["rules_rs"])
}

func TestDetect_SingleQuotedInclude(t *testing.T) {
	root := workspaceWith(t, map[string]string{
		"MODULE.bazel":              "include('//:.gavel/gavel.MODULE.bazel')\n",
		".gavel/gavel.MODULE.bazel": "bazel_dep(name = 'gavel_tools_go', version = '1')\n",
	})

	assert.True(t, detected(t, root)["gavel_tools_go"])
}

func TestDetect_ACommentMarkInsideSingleQuotesIsNotAComment(t *testing.T) {
	root := workspaceWith(t, map[string]string{"MODULE.bazel": "bazel_dep(name = 'rules_a', version = '1', repo_name = '#x')\nbazel_dep(name = 'rules_b', version = '1')\n"})

	deps := detected(t, root)

	assert.True(t, deps["rules_a"])
	assert.True(t, deps["rules_b"])
}

func TestDetect_ADoubleQuoteInsideSingleQuotesDoesNotOpenAString(t *testing.T) {
	root := workspaceWith(t, map[string]string{"MODULE.bazel": "bazel_dep(name = 'rules_a', version = '1', repo_name = 'a\"b')\n# bazel_dep(name = 'rules_c', version = '1')\nbazel_dep(name = 'rules_b', version = '1')\n"})

	deps := detected(t, root)

	assert.True(t, deps["rules_b"])
	assert.False(t, deps["rules_c"])
}

func TestSites_SayTheLineAndTheVersionOfEachDeclaration(t *testing.T) {
	root := workspaceWith(t, map[string]string{
		"MODULE.bazel": "module(name = 'app')\nbazel_dep(name = 'rules_go', version = '0.50.0')\nbazel_dep(\n    name = \"rules_rs\",\n    version = \"0.2.4\",\n)\nbazel_dep(name = \"no_version\")\n",
	})

	sites, err := moduledeps.Sites(root)

	require.NoError(t, err)
	assert.Equal(t, []moduledeps.Site{{Module: "rules_go", RepoName: "rules_go", File: "MODULE.bazel", Line: 2, Version: "0.50.0"}}, sites["rules_go"])
	assert.Equal(t, []moduledeps.Site{{Module: "rules_rs", RepoName: "rules_rs", File: "MODULE.bazel", Line: 3, Version: "0.2.4"}}, sites["rules_rs"])
	assert.Equal(t, []moduledeps.Site{{Module: "no_version", RepoName: "no_version", File: "MODULE.bazel", Line: 7, Version: ""}}, sites["no_version"])
}

func TestRepos_GroupTheDeclarationsByTheRepoNameBazelSees(t *testing.T) {
	root := workspaceWith(t, map[string]string{
		"MODULE.bazel": `bazel_dep(name = "rules_cc", version = "0.0.9", repo_name = "cc1")` + "\n" +
			`bazel_dep(name = "rules_cc", version = "0.0.17", repo_name = 'cc2')` + "\n" +
			`bazel_dep(name = "rules_go", version = "1")` + "\n" +
			`bazel_dep(name = "rules_proto", version = "1", repo_name = "rules_go")` + "\n" +
			`bazel_dep(name = "rules_none", version = "1", repo_name = None)` + "\n",
	})

	repos, err := moduledeps.Repos(root)

	require.NoError(t, err)
	assert.Len(t, repos["cc1"], 1)
	assert.Len(t, repos["cc2"], 1)
	assert.Empty(t, repos["rules_cc"])
	require.Len(t, repos["rules_go"], 2)
	assert.Equal(t, "rules_go", repos["rules_go"][0].Module)
	assert.Equal(t, "rules_proto", repos["rules_go"][1].Module)
	assert.Empty(t, repos[""], "a bazel_dep with no repo name defines none")
	assert.Empty(t, repos["None"])
}
