//go:build e2e

package e2e_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	goMainWithOneError = "// Command direct removes a file.\npackage main\n\nimport \"os\"\n\nfunc main() {\n\tos.Remove(\"x\")\n}\n"
	goMainWithoutFault = "// Command direct says which program it is.\npackage main\n\nimport \"os\"\n\nfunc main() {\n\tos.Exit(len(os.Args) - 1)\n}\n"

	goBinaryWithItsOwnCode = `load("@rules_go//go:def.bzl", "go_binary")

go_binary(
    name = "direct",
    srcs = ["main.go"],
)
`
	goBinaryThatEmbedsItsLibrary = `load("@rules_go//go:def.bzl", "go_binary", "go_library")

go_library(
    name = "direct_lib",
    srcs = ["main.go"],
    importpath = "github.com/example/go-repo/direct",
)

go_binary(
    name = "direct",
    embed = [":direct_lib"],
)
`
)

func TestJudge_TheCodeWrittenDirectlyInAGoBinaryIsJudgedLikeTheOneOfALibrary(t *testing.T) {
	workspace := usableWorkspace(t)
	createdFile(t, workspace, "direct/beside/beside.go", uncommittedSource("beside"))
	createdFile(t, workspace, "direct/beside/BUILD.bazel", goLibraryBuild("beside", "github.com/example/go-repo/direct/beside"))
	config := declared(t, "go-binary", declaration(gatedProject("direct", "//direct/...", goTools, strictFindingsGate)))
	judge := func(t *testing.T) (judgedProject, gavelResult) {
		t.Helper()
		result := runGavelInDir(t, workspace, "judge", "--config="+config, "--commit=c1", "--branch=main", "--no-baseline-update", "--json")
		return judgedProjects(t, result)["direct"], result
	}
	builds := map[string]string{"its own code": goBinaryWithItsOwnCode, "the library it embeds": goBinaryThatEmbedsItsLibrary}

	for name, build := range builds {
		t.Run(name, func(t *testing.T) {
			createdFile(t, workspace, "direct/BUILD.bazel", build)
			createdFile(t, workspace, "direct/main.go", goMainWithOneError)

			faulty, result := judge(t)

			require.NotNil(t, faulty.FindingsCount, "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
			assert.Equal(t, 1, *faulty.FindingsCount, "the fault is told, and once")
			assert.Equal(t, "fail", faulty.Verdict)
			assert.Equal(t, 1, result.ExitCode)
			assert.Contains(t, result.Stdout, "direct/main.go")

			changedFile(t, workspace, "direct/main.go", goMainWithoutFault)
			clean, control := judge(t)

			require.NotNil(t, clean.FindingsCount, "stdout: %s\nstderr: %s", control.Stdout, control.Stderr)
			assert.Zero(t, *clean.FindingsCount)
			assert.Equal(t, "pass", clean.Verdict, "the control: the same binary without the fault")
			assert.Equal(t, 0, control.ExitCode)
		})
	}
}
