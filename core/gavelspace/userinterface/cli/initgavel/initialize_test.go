package initgavel

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const fixedWorkspace = "/tmp"

func validGavelYAML(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "gavel.yaml")
	content := `name: test-project
projects:
  - name: api
    pattern: //api/...
    tooling: {go: [golangci-lint]}
`
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	return path
}

func testCmd(buf *bytes.Buffer) *cobra.Command {
	cmd := &cobra.Command{}
	cmd.SetOut(buf)
	return cmd
}

func workspaceResolver(path string) WorkspaceResolver {
	return func() (string, error) { return path, nil }
}

func TestRun_FromConfig(t *testing.T) {
	var buf bytes.Buffer
	workspace := t.TempDir()
	sourceFile := validGavelYAML(t)

	opts := Options{From: sourceFile}
	err := run(testCmd(&buf), opts, workspaceResolver(workspace), &fakeInstaller{}, &fakeCatalog{}, realReader)

	require.NoError(t, err)
	output := buf.String()
	assert.Contains(t, output, "INIT")
	assert.Contains(t, output, "CONFIG")
	assert.Contains(t, output, "CREATED")
	assert.Contains(t, output, "BAZEL")
	assert.Contains(t, output, "MODULE")
	assert.Contains(t, output, "test-project")
	assert.Contains(t, output, "SO ORDERED")
}

func TestRun_FromConfigReadError(t *testing.T) {
	var buf bytes.Buffer
	workspace := t.TempDir()

	opts := Options{From: "/nonexistent/gavel.yaml"}
	err := run(testCmd(&buf), opts, workspaceResolver(workspace), &fakeInstaller{}, &fakeCatalog{}, realReader)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "read")
}

func TestRun_WorkspaceError(t *testing.T) {
	var buf bytes.Buffer
	resolver := func() (string, error) { return "", errors.New("no workspace") }

	err := run(testCmd(&buf), Options{From: "x.yaml"}, resolver, &fakeInstaller{}, &fakeCatalog{}, realReader)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "no workspace")
}

func TestRun_ModifiedFiles(t *testing.T) {
	var buf bytes.Buffer
	workspace := t.TempDir()
	sourceFile := validGavelYAML(t)

	inst := &fakeInstaller{}
	opts := Options{From: sourceFile}
	err := run(testCmd(&buf), opts, workspaceResolver(workspace), inst, &fakeCatalog{}, realReader)

	require.NoError(t, err)
	output := buf.String()
	assert.Contains(t, output, ".bazelrc")
	assert.Contains(t, output, "MODULE.bazel")
	assert.Contains(t, output, "UPDATED")
	assert.Contains(t, output, "golangci_lint_binary")
}

func TestRun_ExecuteError(t *testing.T) {
	var buf bytes.Buffer
	workspace := t.TempDir()
	sourceFile := validGavelYAML(t)

	inst := &fakeInstaller{installErr: errors.New("install failed")}
	opts := Options{From: sourceFile}
	err := run(testCmd(&buf), opts, workspaceResolver(workspace), inst, &fakeCatalog{}, realReader)

	require.Error(t, err)
	assert.Contains(t, buf.String(), "FAILED")
}

func TestRun_ConfigDefault(t *testing.T) {
	var buf bytes.Buffer
	workspace := t.TempDir()
	sourceFile := validGavelYAML(t)

	opts := Options{From: sourceFile}
	err := run(testCmd(&buf), opts, workspaceResolver(workspace), &fakeInstaller{}, &fakeCatalog{}, realReader)

	require.NoError(t, err)
	_, statErr := os.Stat(filepath.Join(workspace, ".gavel/gavel.yaml"))
	assert.NoError(t, statErr)
}

func TestRun_HeaderWriteError(t *testing.T) {
	w := &errWriter{}
	cmd := &cobra.Command{}
	cmd.SetOut(w)

	err := run(cmd, Options{From: "x.yaml"}, workspaceResolver(fixedWorkspace), &fakeInstaller{}, &fakeCatalog{}, realReader)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write error")
}

type errWriter struct{}

func (e *errWriter) Write(_ []byte) (int, error) {
	return 0, errors.New("write error")
}

func TestFileStatus_Modified(t *testing.T) {
	modified := map[string]bool{".bazelrc": true}
	assert.Equal(t, "UPDATED", fileStatus(modified, ".bazelrc", "UPDATED"))
}

func TestFileStatus_Unchanged(t *testing.T) {
	modified := map[string]bool{}
	assert.Equal(t, "UNCHANGED", fileStatus(modified, ".bazelrc", "UPDATED"))
}

func TestPrintProjectSummary_FormatsOutput(t *testing.T) {
	var buf bytes.Buffer
	projects := []Project{
		{Name: "api", Pattern: "//api/...", Tooling: []string{"go", "java"}},
		{Name: "web", Pattern: "//web/...", Tooling: []string{"typescript"}},
	}

	err := printProjectSummary(&buf, projects)

	require.NoError(t, err)
	assert.Contains(t, buf.String(), "api")
	assert.Contains(t, buf.String(), "//api/...")
	assert.Contains(t, buf.String(), "go, java")
	assert.Contains(t, buf.String(), "web")
}

func TestPrintProjectSummary_WriteError(t *testing.T) {
	projects := []Project{{Name: "api", Pattern: "//api/...", Tooling: []string{"go"}}}

	err := printProjectSummary(&errWriter{}, projects)

	require.Error(t, err)
}

func TestPrintProjectSummary_Empty(t *testing.T) {
	var buf bytes.Buffer

	err := printProjectSummary(&buf, nil)

	require.NoError(t, err)
	assert.Empty(t, buf.String())
}

type countFailWriter struct {
	n   int
	max int
}

func (w *countFailWriter) Write(p []byte) (int, error) {
	w.n++
	if w.n > w.max {
		return 0, errors.New("write error")
	}
	return len(p), nil
}

func TestRun_WriteErrorsAtEachPoint(t *testing.T) {
	for maxWrites := 1; maxWrites <= 15; maxWrites++ {
		t.Run(fmt.Sprintf("failAfter%d", maxWrites), func(t *testing.T) {
			workspace := t.TempDir()
			sourceFile := validGavelYAML(t)
			w := &countFailWriter{max: maxWrites}
			cmd := &cobra.Command{}
			cmd.SetOut(w)
			opts := Options{From: sourceFile}

			err := run(cmd, opts, workspaceResolver(workspace), &fakeInstaller{}, &fakeCatalog{}, realReader)

			require.Error(t, err)
		})
	}
}

func TestRun_ExecuteErrorWriteFails(t *testing.T) {
	workspace := t.TempDir()
	sourceFile := validGavelYAML(t)
	w := &countFailWriter{max: 3}
	cmd := &cobra.Command{}
	cmd.SetOut(w)
	inst := &fakeInstaller{installErr: errors.New("install failed")}
	opts := Options{From: sourceFile}

	err := run(cmd, opts, workspaceResolver(workspace), inst, &fakeCatalog{}, realReader)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write error")
}

func TestNewCommand_ReturnsCommand(t *testing.T) {
	cmd := NewCommand(
		func() (string, error) { return fixedWorkspace, nil },
		&fakeInstaller{},
		&fakeCatalog{},
		realReader,
	)
	assert.Equal(t, "init", cmd.Use)
	assert.NotNil(t, cmd.RunE)
}

func TestNewCommand_HelpOnlyMentionsRealFlags(t *testing.T) {
	cmd := NewCommand(
		func() (string, error) { return fixedWorkspace, nil },
		&fakeInstaller{},
		&fakeCatalog{},
		realReader,
	)

	help := cmd.Long + "\n" + cmd.Example
	flagRef := regexp.MustCompile(`--[a-z][a-z-]*`)
	for _, token := range flagRef.FindAllString(help, -1) {
		name := strings.TrimPrefix(token, "--")
		assert.NotNilf(t, cmd.Flags().Lookup(name),
			"help text references %s but no such flag is registered", token)
	}
}

func TestRun_FromAFileGavelCannotReadWritesNothingAndSaysSo(t *testing.T) {
	cases := map[string]string{
		"a key that nobody reads":   "name: x\nprojectz:\n  - name: api\n",
		"a pattern that is invalid": "name: x\nprojects:\n  - name: api\n    pattern: not-a-pattern\n    tooling: {go: [golangci-lint]}\n",
		"a language without tools":  "name: x\nprojects:\n  - name: api\n    pattern: //api/...\n    tooling: {go: []}\n",
		"no project":                "name: x\n",
		"no name":                   "projects:\n  - name: api\n    pattern: //api/...\n    tooling: {go: [golangci-lint]}\n",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			workspace := t.TempDir()
			good := "name: kept\nprojects:\n  - name: api\n    pattern: //api/...\n    tooling: {go: [golangci-lint]}\n"
			require.NoError(t, os.MkdirAll(filepath.Join(workspace, ".gavel"), 0o755))
			require.NoError(t, os.WriteFile(filepath.Join(workspace, ".gavel", "gavel.yaml"), []byte(good), 0o600))
			source := filepath.Join(t.TempDir(), "source.yaml")
			require.NoError(t, os.WriteFile(source, []byte(content), 0o600))
			installer := &fakeInstaller{}
			var buf bytes.Buffer

			err := run(testCmd(&buf), Options{From: source}, workspaceResolver(workspace), installer, &fakeCatalog{}, realReader)

			require.Error(t, err)
			kept, readErr := os.ReadFile(filepath.Join(workspace, ".gavel", "gavel.yaml"))
			require.NoError(t, readErr)
			assert.Equal(t, good, string(kept))
			assert.Empty(t, installer.workspace)
			assert.NotContains(t, buf.String(), "CREATED")
			assert.NoFileExists(t, filepath.Join(workspace, ".gavel", "architecture.yml"))
		})
	}
}

func TestRun_FromAFileGavelCanReadWritesTheFileAndInstalls(t *testing.T) {
	workspace := t.TempDir()
	source := validGavelYAML(t)
	installer := &fakeInstaller{}

	err := run(testCmd(&bytes.Buffer{}), Options{From: source}, workspaceResolver(workspace), installer, &fakeCatalog{}, realReader)

	require.NoError(t, err)
	assert.FileExists(t, filepath.Join(workspace, ".gavel", "gavel.yaml"))
	assert.Equal(t, []string{"go"}, installer.tooling)
}

func TestNewCommandPanicsWithoutAConfigReader(t *testing.T) {
	assert.Panics(t, func() {
		NewCommand(func() (string, error) { return fixedWorkspace, nil }, &fakeInstaller{}, &fakeCatalog{}, nil)
	})
}
