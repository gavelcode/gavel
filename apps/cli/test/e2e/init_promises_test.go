//go:build e2e

package e2e_test

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	setupCommandLimit = 2 * time.Minute

	setupGoToolsDeclaration = `name: shop
projects:
    - name: api
      pattern: //...
      tooling:
        go: [golangci-lint, archtest]
      quality_gate:
        findings:
            max_error: 0
        coverage:
            min: 90
        architecture_violations:
            max: 0
`

	setupOtherDeclaration = `name: shop-renamed
projects:
    - name: api
      pattern: //...
      tooling:
        go: [golangci-lint, archtest]
      quality_gate:
        findings:
            max_error: 0
        coverage:
            min: 80
        architecture_violations:
            max: 0
`

	setupLintOnlyDeclaration = `name: shop
projects:
    - name: api
      pattern: //...
      tooling:
        go: [golangci-lint]
      quality_gate:
        findings:
            max_error: 0
`

	setupUnknownToolDeclaration = `name: shop
projects:
    - name: api
      pattern: //...
      tooling:
        go: [golint]
      quality_gate:
        findings:
            max_error: 0
`

	setupYourOwnArchitecture = `layers:
  domain: ["internal/domain/..."]
  application: ["internal/application/..."]

rules:
  - name: my-own-rule-that-init-never-writes
    source: application
    deny: [domain]
`

	setupToolsRegistryLine = "common --registry=https://raw.githubusercontent.com/gavelcode/registry/main/"
	setupTryImportLine     = "try-import %workspace%/.gavel/gavel.bazelrc"
	setupLintConfigTarget  = `name = "gavel_lint_config"`
	setupToolsDependency   = `bazel_dep(name = "gavel_tools", version = `
)

var setupToolsVersionLine = regexp.MustCompile(`(?m)^bazel_dep\(name = "gavel_tools", version = "([^"]+)"\)$`)

func setupBareFiles() map[string]string {
	return map[string]string{
		"MODULE.bazel":                "module(name = \"mine\", version = \"1.2.3\")\n\n# keep me\nbazel_dep(name = \"rules_go\", version = \"0.60.0\")\n",
		".bazelrc":                    "# my flags\nbuild --verbose_failures\n",
		"BUILD.bazel":                 "# root\nexports_files([\"go.mod\"])\n",
		"go.mod":                      "module example.com/shop\n\ngo 1.25\n",
		"internal/domain/domain.go":   "package domain\n",
		"internal/application/app.go": "package application\n",
	}
}

func setupRepository(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for relative, content := range files {
		path := filepath.Join(root, relative)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	}
	return root
}

func setupBareRepository(t *testing.T) string {
	t.Helper()
	return setupRepository(t, setupBareFiles())
}

func setupDeclarationFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "declaration.yaml")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	return path
}

func setupInitialized(t *testing.T) string {
	t.Helper()
	root := setupBareRepository(t)
	result := runGavelInDir(t, root, "init", "--from="+setupDeclarationFile(t, setupGoToolsDeclaration))
	require.Equal(t, 0, result.ExitCode, "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
	return root
}

func setupTree(t *testing.T, root string) map[string]string {
	t.Helper()
	found := map[string]string{}
	require.NoError(t, filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(root, path)
		if err != nil || relative == "." {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if entry.IsDir() {
			found[relative+"/"] = info.Mode().String()
			return nil
		}
		data, err := os.ReadFile(path)
		if os.IsPermission(err) {
			found[relative] = info.Mode().String() + "\nunreadable"
			return nil
		}
		if err != nil {
			return err
		}
		found[relative] = info.Mode().String() + "\n" + string(data)
		return nil
	}))
	return found
}

func setupChanged(before, after map[string]string) []string {
	var changed []string
	for path, content := range after {
		if previous, existed := before[path]; !existed || previous != content {
			changed = append(changed, path)
		}
	}
	for path := range before {
		if _, stays := after[path]; !stays {
			changed = append(changed, path)
		}
	}
	sort.Strings(changed)
	return changed
}

func setupRead(t *testing.T, root, relative string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, relative))
	require.NoError(t, err)
	return string(data)
}

func setupWrite(t *testing.T, root, relative, content string) {
	t.Helper()
	path := filepath.Join(root, relative)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

func setupReplace(t *testing.T, root, relative, old, replacement string) {
	t.Helper()
	content := setupRead(t, root, relative)
	require.Contains(t, content, old)
	setupWrite(t, root, relative, strings.Replace(content, old, replacement, 1))
}

func setupExists(root, relative string) bool {
	_, err := os.Stat(filepath.Join(root, relative))
	return err == nil
}

func setupRunWithPath(t *testing.T, root, path string, args ...string) gavelResult {
	t.Helper()
	return setupRunIn(t, root, nil, []string{"PATH=" + path}, args...)
}

func setupRunWith(t *testing.T, root string, stdin io.Reader, args ...string) gavelResult {
	t.Helper()
	return setupRunIn(t, root, stdin, nil, args...)
}

func setupRunIn(t *testing.T, root string, stdin io.Reader, environment []string, args ...string) gavelResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), setupCommandLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, gavelBinary(t), args...)
	cmd.Dir = root
	for _, variable := range os.Environ() {
		if !strings.HasPrefix(variable, "BUILD_WORKSPACE_DIRECTORY=") && !strings.HasPrefix(variable, "GAVEL_") && !(len(environment) > 0 && strings.HasPrefix(variable, "PATH=")) {
			cmd.Env = append(cmd.Env, variable)
		}
	}
	cmd.Env = append(cmd.Env, "GAVEL_LOG_LEVEL=error")
	cmd.Env = append(cmd.Env, environment...)
	if len(args) > 0 && (args[0] == "validate" || args[0] == "judge") {
		setupExpungeWhenDone(t, root)
	}
	cmd.Stdin = stdin
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	require.NoError(t, ctx.Err(), "gavel %s did not end within %s", strings.Join(args, " "), setupCommandLimit)
	exitCode := 0
	if err != nil {
		exitErr, isExit := err.(*exec.ExitError)
		require.True(t, isExit, "run gavel: %v", err)
		exitCode = exitErr.ExitCode()
	}
	return gavelResult{Stdout: stdout.String(), Stderr: stderr.String(), ExitCode: exitCode}
}

var (
	setupBazelStartedIn   = map[string]bool{}
	setupBazelStartedLock sync.Mutex
)

func setupExpungeWhenDone(t *testing.T, root string) {
	t.Helper()
	setupBazelStartedLock.Lock()
	defer setupBazelStartedLock.Unlock()
	key := t.Name() + "|" + root
	if setupBazelStartedIn[key] {
		return
	}
	setupBazelStartedIn[key] = true
	bazelRuns.ExpungeWhenDone(t, projectRoot(t), root)
}

func setupRun(t *testing.T, root string, args ...string) gavelResult {
	t.Helper()
	return setupRunWith(t, root, nil, args...)
}

func setupSaid(result gavelResult) string {
	return result.Stdout + result.Stderr
}

func setupToolsVersion(t *testing.T, root string) string {
	t.Helper()
	found := setupToolsVersionLine.FindStringSubmatch(setupRead(t, root, "MODULE.bazel"))
	require.NotNil(t, found, "MODULE.bazel has no gavel_tools line:\n%s", setupRead(t, root, "MODULE.bazel"))
	return found[1]
}

func setupCountLine(content, line string) int {
	count := 0
	for _, each := range strings.Split(content, "\n") {
		if each == line {
			count++
		}
	}
	return count
}

func setupLinesOnlyAdded(before, after string) (removed []string) {
	remaining := strings.Split(after, "\n")
	for _, line := range strings.Split(before, "\n") {
		index := -1
		for position, candidate := range remaining {
			if candidate == line {
				index = position
				break
			}
		}
		if index < 0 {
			removed = append(removed, line)
			continue
		}
		remaining = remaining[index+1:]
	}
	return removed
}

func setupWrittenInOutput(output string) []string {
	var written []string
	for _, line := range strings.Split(output, "\n") {
		trimmed := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "├─"))
		fields := strings.Split(trimmed, "▌")
		if len(fields) == 2 && strings.TrimSpace(fields[1]) == "WRITTEN" {
			written = append(written, strings.TrimSpace(fields[0]))
		}
	}
	sort.Strings(written)
	return written
}

func setupLayersOf(architecture string) []string {
	var layers []string
	inLayers := false
	for _, line := range strings.Split(architecture, "\n") {
		switch {
		case strings.TrimSpace(line) == "layers:":
			inLayers = true
		case inLayers && strings.HasPrefix(line, "  ") && strings.Contains(line, ":"):
			layers = append(layers, strings.TrimSpace(strings.SplitN(line, ":", 2)[0]))
		case inLayers && !strings.HasPrefix(line, " "):
			inLayers = false
		}
	}
	sort.Strings(layers)
	return layers
}

func setupSkipWhenRoot(t *testing.T) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("file permissions do not stop root")
	}
}

func setupReadOnly(t *testing.T, root, relative string) {
	t.Helper()
	setupSkipWhenRoot(t)
	path := filepath.Join(root, relative)
	require.NoError(t, os.Chmod(path, 0o444))
	t.Cleanup(func() { _ = os.Chmod(path, 0o644) })
}

func setupUnreadable(t *testing.T, root, relative string) {
	t.Helper()
	setupSkipWhenRoot(t)
	path := filepath.Join(root, relative)
	require.NoError(t, os.Chmod(path, 0o000))
	t.Cleanup(func() { _ = os.Chmod(path, 0o644) })
}

var terminalControlSequences = regexp.MustCompile("\x1b(\\[[0-9;?>=]*[A-Za-z]|\\][^\x07\x1b]*(\x07|\x1b\\\\)|[=>])")

type setupTerminal struct {
	lock     sync.Mutex
	output   bytes.Buffer
	consumed int
	input    io.WriteCloser
	finished chan error
}

func setupStartTerminal(t *testing.T, root string, args ...string) *setupTerminal {
	t.Helper()
	quoted := []string{"'" + gavelBinary(t) + "'"}
	for _, arg := range args {
		quoted = append(quoted, "'"+arg+"'")
	}
	command := "stty rows 50 cols 140; exec " + strings.Join(quoted, " ")
	var cmd *exec.Cmd
	if runtime.GOOS == "linux" {
		cmd = exec.Command("script", "-qec", command, "/dev/null")
	} else {
		cmd = exec.Command("script", "-q", "/dev/null", "/bin/sh", "-c", command)
	}
	cmd.Dir = root
	for _, variable := range os.Environ() {
		if !strings.HasPrefix(variable, "BUILD_WORKSPACE_DIRECTORY=") && !strings.HasPrefix(variable, "GAVEL_") && !strings.HasPrefix(variable, "TERM=") {
			cmd.Env = append(cmd.Env, variable)
		}
	}
	cmd.Env = append(cmd.Env, "GAVEL_LOG_LEVEL=error", "TERM=xterm-256color")
	input, err := cmd.StdinPipe()
	require.NoError(t, err)
	stdout, err := cmd.StdoutPipe()
	require.NoError(t, err)
	cmd.Stderr = cmd.Stdout
	require.NoError(t, cmd.Start())
	terminal := &setupTerminal{input: input, finished: make(chan error, 1)}
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		chunk := make([]byte, 4096)
		for {
			count, readErr := stdout.Read(chunk)
			if count > 0 {
				terminal.lock.Lock()
				terminal.output.Write(chunk[:count])
				terminal.lock.Unlock()
				if bytes.Contains(chunk[:count], []byte("\x1b]11;?")) {
					_, _ = input.Write([]byte("\x1b]11;rgb:0000/0000/0000\x1b\\"))
				}
				if bytes.Contains(chunk[:count], []byte("\x1b[6n")) {
					_, _ = input.Write([]byte("\x1b[1;1R"))
				}
			}
			if readErr != nil {
				return
			}
		}
	}()
	go func() {
		<-drained
		terminal.finished <- cmd.Wait()
	}()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = input.Close()
	})
	return terminal
}

func (terminal *setupTerminal) screen() string {
	terminal.lock.Lock()
	defer terminal.lock.Unlock()
	text := terminalControlSequences.ReplaceAllString(terminal.output.String(), "")
	return strings.ReplaceAll(text, "\r", "")
}

func (terminal *setupTerminal) waitFor(t *testing.T, text string) {
	t.Helper()
	deadline := time.Now().Add(setupCommandLimit)
	for {
		terminal.lock.Lock()
		raw := terminalControlSequences.ReplaceAllString(terminal.output.String()[terminal.consumed:], "")
		found := strings.Index(raw, text)
		if found >= 0 {
			terminal.consumed = terminal.output.Len()
		}
		terminal.lock.Unlock()
		if found >= 0 {
			return
		}
		require.True(t, time.Now().Before(deadline), "the terminal never showed %q; it showed:\n%s", text, terminal.screen())
		time.Sleep(20 * time.Millisecond)
	}
}

func (terminal *setupTerminal) send(t *testing.T, keys string) {
	t.Helper()
	_, err := terminal.input.Write([]byte(keys))
	require.NoError(t, err)
}

func (terminal *setupTerminal) end(t *testing.T) string {
	t.Helper()
	select {
	case err := <-terminal.finished:
		require.NoError(t, err, "the command ended with an error; it showed:\n%s", terminal.screen())
	case <-time.After(setupCommandLimit):
		t.Fatalf("the command did not end within %s; it showed:\n%s", setupCommandLimit, terminal.screen())
	}
	return terminal.screen()
}

func (terminal *setupTerminal) endWithFailure(t *testing.T) string {
	t.Helper()
	select {
	case err := <-terminal.finished:
		require.Error(t, err, "the command was expected to fail; it showed:\n%s", terminal.screen())
	case <-time.After(setupCommandLimit):
		t.Fatalf("the command did not end within %s; it showed:\n%s", setupCommandLimit, terminal.screen())
	}
	return terminal.screen()
}

func setupAnswerTheQuestions(t *testing.T, root, workspaceName, projectName, pattern string) string {
	t.Helper()
	terminal := setupStartTerminal(t, root, "init")
	terminal.waitFor(t, "Identifies this workspace")
	terminal.send(t, strings.Repeat("\x7f", len(filepath.Base(root)))+workspaceName+"\r")
	terminal.waitFor(t, "A label for this project")
	terminal.send(t, projectName+"\r")
	terminal.waitFor(t, "Bazel pattern")
	terminal.send(t, pattern+"\r")
	terminal.waitFor(t, "Languages for project 1")
	terminal.send(t, " ")
	terminal.send(t, "\r")
	terminal.waitFor(t, "Add another project?")
	terminal.send(t, "n")
	terminal.send(t, "\r")
	return terminal.end(t)
}

func TestInitPromises(t *testing.T) {
	t.Run("init-01 a file that cannot be used leaves every file as it was", func(t *testing.T) {
		root := setupInitialized(t)
		before := setupTree(t, root)
		unusable := setupDeclarationFile(t, setupUnknownToolDeclaration)

		result := setupRun(t, root, "init", "--from="+unusable)

		assert.Equal(t, 1, result.ExitCode, setupSaid(result))
		assert.Contains(t, setupSaid(result), `unknown tool "golint"`)
		assert.Empty(t, setupChanged(before, setupTree(t, root)))

		usable := setupRun(t, root, "init", "--from="+setupDeclarationFile(t, setupOtherDeclaration))
		require.Equal(t, 0, usable.ExitCode, setupSaid(usable))
		assert.Equal(t, []string{".gavel/gavel.yaml"}, setupChanged(before, setupTree(t, root)))
	})

	t.Run("init-02 a failed install step leaves no new gavel.yaml", func(t *testing.T) {
		root := setupBareRepository(t)
		setupReadOnly(t, root, "MODULE.bazel")

		result := setupRun(t, root, "init", "--from="+setupDeclarationFile(t, setupGoToolsDeclaration))

		assert.Equal(t, 1, result.ExitCode, setupSaid(result))
		assert.Contains(t, setupSaid(result), "MODULE.bazel")
		assert.Contains(t, setupSaid(result), "permission denied")
		assert.False(t, setupExists(root, ".gavel/gavel.yaml"))

		require.NoError(t, os.Chmod(filepath.Join(root, "MODULE.bazel"), 0o644))
		healthy := setupRun(t, root, "init", "--from="+setupDeclarationFile(t, setupGoToolsDeclaration))
		require.Equal(t, 0, healthy.ExitCode, setupSaid(healthy))
		assert.True(t, setupExists(root, ".gavel/gavel.yaml"))
	})

	t.Run("init-03 without --force and without --from an existing gavel.yaml stays", func(t *testing.T) {
		root := setupInitialized(t)
		setupWrite(t, root, ".gavel/gavel.yaml", setupOtherDeclaration)
		before := setupTree(t, root)

		result := setupRun(t, root, "init")

		assert.Equal(t, 0, result.ExitCode, setupSaid(result))
		assert.Contains(t, result.Stdout, "Config already exists: .gavel/gavel.yaml")
		assert.Empty(t, setupChanged(before, setupTree(t, root)))

		replaced := setupRun(t, root, "init", "--from="+setupDeclarationFile(t, setupGoToolsDeclaration))
		require.Equal(t, 0, replaced.ExitCode, setupSaid(replaced))
		assert.Equal(t, setupGoToolsDeclaration, setupRead(t, root, ".gavel/gavel.yaml"))
	})

	t.Run("init-04 --from the file that is there leaves it byte for byte", func(t *testing.T) {
		root := setupInitialized(t)
		handWritten := "# written by hand\nname:   shop  \n\nprojects:\n    - name: api\n      pattern:    //...\n      tooling:\n        go: [golangci-lint,   archtest]   # both\n      quality_gate:\n        findings:\n            max_error: 0\n        architecture_violations:\n            max: 0\n\n\n"
		setupWrite(t, root, ".gavel/gavel.yaml", strings.TrimSuffix(handWritten, "\n"))

		result := setupRun(t, root, "init", "--from=.gavel/gavel.yaml")

		require.Equal(t, 0, result.ExitCode, setupSaid(result))
		assert.Equal(t, strings.TrimSuffix(handWritten, "\n"), setupRead(t, root, ".gavel/gavel.yaml"))

		other := setupRun(t, root, "init", "--from="+setupDeclarationFile(t, handWritten))
		require.Equal(t, 0, other.ExitCode, setupSaid(other))
		assert.Equal(t, handWritten, setupRead(t, root, ".gavel/gavel.yaml"))
	})

	t.Run("init-05 --from does not change an architecture.yml that exists", func(t *testing.T) {
		root := setupInitialized(t)
		setupWrite(t, root, ".gavel/architecture.yml", setupYourOwnArchitecture)
		before := setupTree(t, root)

		result := setupRun(t, root, "init", "--from=.gavel/gavel.yaml")

		require.Equal(t, 0, result.ExitCode, setupSaid(result))
		assert.Equal(t, setupYourOwnArchitecture, setupRead(t, root, ".gavel/architecture.yml"))
		assert.NotContains(t, setupChanged(before, setupTree(t, root)), ".gavel/architecture.yml")

		require.NoError(t, os.Remove(filepath.Join(root, ".gavel/architecture.yml")))
		proposed := setupRun(t, root, "init", "--from=.gavel/gavel.yaml")
		require.Equal(t, 0, proposed.ExitCode, setupSaid(proposed))
		assert.NotEqual(t, setupYourOwnArchitecture, setupRead(t, root, ".gavel/architecture.yml"), "init writes its own when there is none")
	})

	t.Run("init-06 init never changes a file of the baseline", func(t *testing.T) {
		root := setupInitialized(t)
		setupWrite(t, root, ".gavel/baseline/api/findings", "fingerprint-one\tdetails\n")
		setupWrite(t, root, ".gavel/baseline/api/coverage.json", "{\"total\":71.5}\n")
		baselineBefore := map[string]string{}
		for path, content := range setupTree(t, root) {
			if strings.HasPrefix(path, ".gavel/baseline") {
				baselineBefore[path] = content
			}
		}
		require.Len(t, baselineBefore, 4)
		treeBefore := setupTree(t, root)

		fromRun := setupRun(t, root, "init", "--from=.gavel/gavel.yaml")
		forcedRun := setupRun(t, root, "init", "--force", "--from="+setupDeclarationFile(t, setupOtherDeclaration))
		forceAlone := setupRun(t, root, "init", "--force")

		require.Equal(t, 0, fromRun.ExitCode, setupSaid(fromRun))
		require.Equal(t, 0, forcedRun.ExitCode, setupSaid(forcedRun))
		assert.Contains(t, setupChanged(treeBefore, setupTree(t, root)), ".gavel/gavel.yaml", "the runs did rewrite what they own")
		baselineAfter := map[string]string{}
		for path, content := range setupTree(t, root) {
			if strings.HasPrefix(path, ".gavel/baseline") {
				baselineAfter[path] = content
			}
		}
		assert.Equal(t, baselineBefore, baselineAfter)
		assert.Equal(t, 1, forceAlone.ExitCode, "without a terminal --force alone cannot ask: "+setupSaid(forceAlone))
	})

	t.Run("init-07 a gavel.yaml at the root is never written unless --config names it", func(t *testing.T) {
		root := setupBareRepository(t)
		setupWrite(t, root, "gavel.yaml", setupGoToolsDeclaration)

		result := setupRun(t, root, "init", "--from=gavel.yaml")

		require.Equal(t, 0, result.ExitCode, setupSaid(result))
		assert.Equal(t, setupGoToolsDeclaration, setupRead(t, root, "gavel.yaml"))
		assert.Equal(t, setupGoToolsDeclaration, setupRead(t, root, ".gavel/gavel.yaml"))

		named := setupRun(t, root, "init", "--from="+setupDeclarationFile(t, setupOtherDeclaration), "--config=gavel.yaml")
		require.Equal(t, 0, named.ExitCode, setupSaid(named))
		assert.Equal(t, setupOtherDeclaration, setupRead(t, root, "gavel.yaml"), "named by --config it is written")
	})

	t.Run("init-08 the lines that were there are still there", func(t *testing.T) {
		root := setupBareRepository(t)
		before := map[string]string{}
		for _, file := range []string{".bazelrc", "MODULE.bazel", "BUILD.bazel"} {
			before[file] = setupRead(t, root, file)
		}

		result := setupRun(t, root, "init", "--from="+setupDeclarationFile(t, setupGoToolsDeclaration))

		require.Equal(t, 0, result.ExitCode, setupSaid(result))
		for file, content := range before {
			assert.Empty(t, setupLinesOnlyAdded(content, setupRead(t, root, file)), file)
			assert.Greater(t, len(setupRead(t, root, file)), len(content), "%s got lines added", file)
		}

		version := setupToolsVersion(t, root)
		old := `bazel_dep(name = "gavel_tools", version = "0.0.1")`
		setupReplace(t, root, "MODULE.bazel", `bazel_dep(name = "gavel_tools", version = "`+version+`")`, old)
		upgradedBefore := setupRead(t, root, "MODULE.bazel")

		upgrade := setupRun(t, root, "init", "--from=.gavel/gavel.yaml")

		require.Equal(t, 0, upgrade.ExitCode, setupSaid(upgrade))
		assert.Equal(t, []string{old}, setupLinesOnlyAdded(upgradedBefore, setupRead(t, root, "MODULE.bazel")))
		assert.Equal(t, version, setupToolsVersion(t, root))
	})

	t.Run("init-09 an empty --config stops init before it writes", func(t *testing.T) {
		root := setupInitialized(t)
		before := setupTree(t, root)
		other := setupDeclarationFile(t, setupOtherDeclaration)

		result := setupRun(t, root, "init", "--from="+other, "--config=")

		assert.Equal(t, 1, result.ExitCode, setupSaid(result))
		assert.Contains(t, setupSaid(result), "the config path was given empty")
		assert.Empty(t, setupChanged(before, setupTree(t, root)))

		withoutIt := setupRun(t, root, "init", "--from="+other)
		require.Equal(t, 0, withoutIt.ExitCode, setupSaid(withoutIt))
		assert.Equal(t, setupOtherDeclaration, setupRead(t, root, ".gavel/gavel.yaml"))
	})

	t.Run("init-10 archtest without architecture.yml and without folders writes nothing", func(t *testing.T) {
		files := setupBareFiles()
		delete(files, "internal/domain/domain.go")
		delete(files, "internal/application/app.go")
		files["server/server.go"] = "package server\n"
		root := setupRepository(t, files)
		before := setupTree(t, root)

		result := setupRun(t, root, "init", "--from="+setupDeclarationFile(t, setupGoToolsDeclaration))

		assert.Equal(t, 1, result.ExitCode, setupSaid(result))
		assert.Contains(t, setupSaid(result), `project "api" selects archtest`)
		assert.Empty(t, setupChanged(before, setupTree(t, root)))

		dddcheck := strings.Replace(setupGoToolsDeclaration, "[golangci-lint, archtest]", "[dddcheck]", 1)
		dddResult := setupRun(t, root, "init", "--from="+setupDeclarationFile(t, dddcheck))
		assert.Equal(t, 1, dddResult.ExitCode, setupSaid(dddResult))
		assert.Contains(t, setupSaid(dddResult), "dddcheck")
		assert.Empty(t, setupChanged(before, setupTree(t, root)))

		lintOnly := setupRun(t, root, "init", "--from="+setupDeclarationFile(t, setupLintOnlyDeclaration))
		assert.Equal(t, 0, lintOnly.ExitCode, "the same repository takes a file that needs no layers: "+setupSaid(lintOnly))
	})

	t.Run("init-11 a file that init cannot read or write stops it before it writes anything", func(t *testing.T) {
		setupSkipWhenRoot(t)
		hindrances := map[string]struct {
			unsettle func(t *testing.T, root string)
			hinder   func(t *testing.T, root string)
			names    string
		}{
			"an imported bazelrc that cannot be read": {
				hinder: func(t *testing.T, root string) {
					setupWrite(t, root, "extra.bazelrc", "build --verbose_failures\n")
					setupWrite(t, root, ".bazelrc", setupRead(t, root, ".bazelrc")+"import %workspace%/extra.bazelrc\n")
					setupUnreadable(t, root, "extra.bazelrc")
				},
				names: "extra.bazelrc",
			},
			"an imported bazelrc that is a folder": {
				hinder: func(t *testing.T, root string) {
					require.NoError(t, os.MkdirAll(filepath.Join(root, "extra.bazelrc"), 0o755))
					setupWrite(t, root, ".bazelrc", setupRead(t, root, ".bazelrc")+"import %workspace%/extra.bazelrc\n")
				},
				names: "extra.bazelrc",
			},
			"a module file included that cannot be read": {
				hinder: func(t *testing.T, root string) {
					setupWrite(t, root, "extra.MODULE.bazel", "bazel_dep(name = \"rules_cc\", version = \"0.1.0\")\n")
					setupWrite(t, root, "MODULE.bazel", setupRead(t, root, "MODULE.bazel")+"include(\"//:extra.MODULE.bazel\")\n")
					setupUnreadable(t, root, "extra.MODULE.bazel")
				},
				names: "extra.MODULE.bazel",
			},
			"a MODULE.bazel that cannot be written": {
				unsettle: func(t *testing.T, root string) {
					setupReplace(t, root, "MODULE.bazel", `include("//:.gavel/gavel.MODULE.bazel")`, "")
				},
				hinder: func(t *testing.T, root string) { setupReadOnly(t, root, "MODULE.bazel") },
				names:  "MODULE.bazel",
			},
			"a .bazelrc that cannot be written": {
				unsettle: func(t *testing.T, root string) { setupReplace(t, root, ".bazelrc", setupTryImportLine, "") },
				hinder:   func(t *testing.T, root string) { setupReadOnly(t, root, ".bazelrc") },
				names:    ".bazelrc",
			},
			"a BUILD.bazel that cannot be written": {
				unsettle: func(t *testing.T, root string) {
					setupWrite(t, root, "BUILD.bazel", setupWithoutLintConfigTarget(t, root))
				},
				hinder: func(t *testing.T, root string) { setupReadOnly(t, root, "BUILD.bazel") },
				names:  "BUILD.bazel",
			},
		}
		for name, hindrance := range hindrances {
			t.Run("first init with "+name, func(t *testing.T) {
				root := setupBareRepository(t)
				hindrance.hinder(t, root)
				before := setupTree(t, root)

				result := setupRun(t, root, "init", "--from="+setupDeclarationFile(t, setupGoToolsDeclaration))

				assert.Equal(t, 1, result.ExitCode, setupSaid(result))
				assert.Contains(t, setupSaid(result), hindrance.names)
				assert.Empty(t, setupChanged(before, setupTree(t, root)))
				assert.False(t, setupExists(root, ".gavel"), "init made the folder .gavel")
			})

			t.Run("second init with "+name, func(t *testing.T) {
				root := setupInitialized(t)
				if hindrance.unsettle != nil {
					hindrance.unsettle(t, root)
				}
				hindrance.hinder(t, root)
				before := setupTree(t, root)

				result := setupRun(t, root, "init", "--from="+setupDeclarationFile(t, setupLintOnlyDeclaration))

				assert.Equal(t, 1, result.ExitCode, setupSaid(result))
				assert.Contains(t, setupSaid(result), hindrance.names)
				assert.Empty(t, setupChanged(before, setupTree(t, root)))
			})
		}

		t.Run("the same init works when nothing is in the way", func(t *testing.T) {
			root := setupBareRepository(t)
			setupWrite(t, root, "extra.bazelrc", "build --verbose_failures\n")
			setupWrite(t, root, ".bazelrc", setupRead(t, root, ".bazelrc")+"import %workspace%/extra.bazelrc\n")
			setupUnreadable(t, root, "extra.bazelrc")
			refused := setupRun(t, root, "init", "--from="+setupDeclarationFile(t, setupGoToolsDeclaration))
			require.Equal(t, 1, refused.ExitCode, setupSaid(refused))
			require.NoError(t, os.Chmod(filepath.Join(root, "extra.bazelrc"), 0o644))

			result := setupRun(t, root, "init", "--from="+setupDeclarationFile(t, setupGoToolsDeclaration))

			assert.Equal(t, 0, result.ExitCode, setupSaid(result))
			assert.True(t, setupExists(root, ".gavel/gavel.bazelrc"))
			assert.Contains(t, setupRead(t, root, ".bazelrc"), setupTryImportLine)
		})

		t.Run("a read only file that init would not change does not stop it", func(t *testing.T) {
			root := setupInitialized(t)
			setupReadOnly(t, root, "MODULE.bazel")
			setupReadOnly(t, root, ".bazelrc")
			setupReadOnly(t, root, "BUILD.bazel")

			result := setupRun(t, root, "init", "--from=.gavel/gavel.yaml")

			assert.Equal(t, 0, result.ExitCode, setupSaid(result))
		})
	})

	t.Run("init-12 an architecture.yml that no run can use stops init", func(t *testing.T) {
		root := setupInitialized(t)
		architecture := setupRead(t, root, ".gavel/architecture.yml")
		setupWrite(t, root, ".gavel/architecture.yml", strings.Replace(architecture, "layers:", "layerz:", 1))
		before := setupTree(t, root)

		result := setupRun(t, root, "init", "--from=.gavel/gavel.yaml")

		assert.Equal(t, 1, result.ExitCode, setupSaid(result))
		assert.Contains(t, setupSaid(result), `the key "layerz" is not one this file knows`)
		assert.Contains(t, setupSaid(result), "architecture")
		assert.Empty(t, setupChanged(before, setupTree(t, root)))

		setupWrite(t, root, ".gavel/architecture.yml", architecture)
		repaired := setupRun(t, root, "init", "--from=.gavel/gavel.yaml")
		assert.Equal(t, 0, repaired.ExitCode, setupSaid(repaired))
	})

	t.Run("init-13 a gavel_tools module declared by hand is not changed", func(t *testing.T) {
		root := setupBareRepository(t)
		byHand := `bazel_dep(name = "gavel_tools_go", version = "0.0.1")`
		setupWrite(t, root, "MODULE.bazel", setupRead(t, root, "MODULE.bazel")+byHand+"\n")

		result := setupRun(t, root, "init", "--from="+setupDeclarationFile(t, setupGoToolsDeclaration))

		require.Equal(t, 0, result.ExitCode, setupSaid(result))
		assert.Equal(t, 1, setupCountLine(setupRead(t, root, "MODULE.bazel"), byHand))
		assert.NotContains(t, setupRead(t, root, ".gavel/gavel.MODULE.bazel"), "gavel_tools_go")

		plain := setupBareRepository(t)
		setupRun(t, plain, "init", "--from="+setupDeclarationFile(t, setupGoToolsDeclaration))
		assert.Contains(t, setupRead(t, plain, ".gavel/gavel.MODULE.bazel"), `bazel_dep(name = "gavel_tools_go"`)
	})

	t.Run("init-14 validate finds no problem after a successful init", func(t *testing.T) {
		root := setupBareRepository(t)
		initResult := setupRun(t, root, "init", "--from="+setupDeclarationFile(t, setupGoToolsDeclaration))
		require.Equal(t, 0, initResult.ExitCode, setupSaid(initResult))

		validated := setupRun(t, root, "validate")

		assert.Equal(t, 0, validated.ExitCode, setupSaid(validated))
		assert.Contains(t, validated.Stdout, "VALID  Gavel structure is valid")

		require.NoError(t, os.Remove(filepath.Join(root, ".gavel/gavel.bazelrc")))
		assert.Equal(t, 1, setupRun(t, root, "validate").ExitCode, "validate does look")
	})

	t.Run("init-15 a first init creates the three files", func(t *testing.T) {
		root := setupBareRepository(t)
		require.False(t, setupExists(root, ".gavel"))

		result := setupRun(t, root, "init", "--from="+setupDeclarationFile(t, setupGoToolsDeclaration))

		require.Equal(t, 0, result.ExitCode, setupSaid(result))
		assert.Equal(t, setupGoToolsDeclaration, setupRead(t, root, ".gavel/gavel.yaml"))
		assert.Contains(t, setupRead(t, root, ".gavel/gavel.bazelrc"), "build:gavel --aspects=")
		assert.Contains(t, setupRead(t, root, ".gavel/gavel.MODULE.bazel"), `bazel_dep(name = "gavel_tools_go"`)
	})

	t.Run("init-16 and init-25 and init-26 in a terminal init asks and writes what it is answered", func(t *testing.T) {
		files := setupBareFiles()
		delete(files, "internal/domain/domain.go")
		delete(files, "internal/application/app.go")
		files["server/server.go"] = "package server\n"
		root := setupRepository(t, files)
		require.False(t, setupExists(root, ".gavel"))

		shown := setupAnswerTheQuestions(t, root, "my-shop", "storefront", "//server/...")

		declaration := setupRead(t, root, ".gavel/gavel.yaml")
		assert.Contains(t, declaration, "name: my-shop\n")
		assert.Contains(t, declaration, "- name: storefront\n")
		assert.Contains(t, declaration, "pattern: //server/...\n")
		assert.Contains(t, declaration, "- golangci-lint\n")
		assert.NotContains(t, declaration, "archtest")
		assert.NotContains(t, declaration, "dddcheck")
		assert.NotContains(t, declaration, "architecture_violations")
		assert.Contains(t, declaration, "findings:")
		assert.Contains(t, declaration, "coverage:")
		assert.Contains(t, shown, "Architecture is not checked for go: none of the folders gavel knows is there")
		assert.Contains(t, shown, "add archtest and dddcheck to the tooling of gavel.yaml")
		assert.False(t, setupExists(root, ".gavel/architecture.yml"))

		withLayers := setupRepository(t, setupBareFiles())
		setupAnswerTheQuestions(t, withLayers, "my-shop", "storefront", "//...")
		assert.Contains(t, setupRead(t, withLayers, ".gavel/gavel.yaml"), "archtest")
		assert.Contains(t, setupRead(t, withLayers, ".gavel/gavel.yaml"), "architecture_violations")
	})

	t.Run("init-17 without a terminal and without --from init does not wait", func(t *testing.T) {
		root := setupBareRepository(t)
		before := setupTree(t, root)

		result := setupRunWith(t, root, strings.NewReader(""), "init")

		assert.Equal(t, 1, result.ExitCode, setupSaid(result))
		assert.Contains(t, setupSaid(result), "there is no terminal to ask them")
		assert.Contains(t, setupSaid(result), "gavel init --from=<its path>")
		assert.Empty(t, setupChanged(before, setupTree(t, root)))

		answered := setupRunWith(t, root, strings.NewReader(""), "init", "--from="+setupDeclarationFile(t, setupGoToolsDeclaration))
		assert.Equal(t, 0, answered.ExitCode, "the same stdin with --from needs no answers: "+setupSaid(answered))
	})

	t.Run("init-18 on a declared workspace init prints the command that repairs it", func(t *testing.T) {
		root := setupInitialized(t)

		second := setupRun(t, root, "init")

		assert.Equal(t, 0, second.ExitCode, setupSaid(second))
		assert.Contains(t, second.Stdout, "To install the Bazel files again, run gavel init --from=.gavel/gavel.yaml.")

		repair := setupRun(t, root, "init", "--from=.gavel/gavel.yaml")
		assert.Equal(t, 0, repair.ExitCode, "the printed command works: "+setupSaid(repair))
	})

	t.Run("init-19 the gavel_lint_config target goes to BUILD.bazel or to BUILD", func(t *testing.T) {
		onlyBuild := setupBareFiles()
		onlyBuild["BUILD"] = onlyBuild["BUILD.bazel"]
		delete(onlyBuild, "BUILD.bazel")
		root := setupRepository(t, onlyBuild)

		result := setupRun(t, root, "init", "--from="+setupDeclarationFile(t, setupGoToolsDeclaration))

		require.Equal(t, 0, result.ExitCode, setupSaid(result))
		assert.Contains(t, setupRead(t, root, "BUILD"), setupLintConfigTarget)
		assert.Contains(t, setupRead(t, root, "BUILD"), "# root\n")
		assert.False(t, setupExists(root, "BUILD.bazel"))

		plain := setupBareRepository(t)
		assert.NotContains(t, setupRead(t, plain, "BUILD.bazel"), setupLintConfigTarget)
		setupRun(t, plain, "init", "--from="+setupDeclarationFile(t, setupGoToolsDeclaration))
		assert.Contains(t, setupRead(t, plain, "BUILD.bazel"), setupLintConfigTarget)
		assert.False(t, setupExists(plain, "BUILD"))
	})

	t.Run("init-20 the Gavel registry address goes to .bazelrc", func(t *testing.T) {
		root := setupBareRepository(t)
		assert.NotContains(t, setupRead(t, root, ".bazelrc"), "gavelcode/registry")

		result := setupRun(t, root, "init", "--from="+setupDeclarationFile(t, setupGoToolsDeclaration))

		require.Equal(t, 0, result.ExitCode, setupSaid(result))
		assert.Equal(t, 1, setupCountLine(setupRead(t, root, ".bazelrc"), setupToolsRegistryLine))
	})

	t.Run("init-21 running --from a second time changes no file", func(t *testing.T) {
		root := setupBareRepository(t)
		declaration := setupDeclarationFile(t, setupGoToolsDeclaration)
		first := setupRun(t, root, "init", "--from="+declaration)
		require.Equal(t, 0, first.ExitCode, setupSaid(first))
		afterFirst := setupTree(t, root)

		second := setupRun(t, root, "init", "--from="+declaration)

		require.Equal(t, 0, second.ExitCode, setupSaid(second))
		assert.Empty(t, setupChanged(afterFirst, setupTree(t, root)))
		for file, line := range map[string]string{
			".bazelrc":     setupToolsRegistryLine,
			"MODULE.bazel": `include("//:.gavel/gavel.MODULE.bazel")`,
		} {
			assert.Equal(t, 1, setupCountLine(setupRead(t, root, file), line), file)
		}
		assert.Equal(t, 1, setupCountLine(setupRead(t, root, ".bazelrc"), setupTryImportLine))
		assert.Equal(t, 1, strings.Count(setupRead(t, root, "MODULE.bazel"), setupToolsDependency))
		assert.Equal(t, 1, strings.Count(setupRead(t, root, "BUILD.bazel"), setupLintConfigTarget))
	})

	t.Run("init-22 a new Gavel puts gavel_tools at its version in one line", func(t *testing.T) {
		root := setupInitialized(t)
		version := setupToolsVersion(t, root)
		require.Regexp(t, `^\d+\.\d+\.\d+$`, version)
		older := `bazel_dep(name = "gavel_tools", version = "0.0.1")`
		setupReplace(t, root, "MODULE.bazel", `bazel_dep(name = "gavel_tools", version = "`+version+`")`, older)

		result := setupRun(t, root, "init", "--from=.gavel/gavel.yaml")

		require.Equal(t, 0, result.ExitCode, setupSaid(result))
		assert.Equal(t, 1, strings.Count(setupRead(t, root, "MODULE.bazel"), setupToolsDependency))
		assert.Equal(t, version, setupToolsVersion(t, root))
		assert.NotContains(t, setupRead(t, root, "MODULE.bazel"), "0.0.1")
	})

	t.Run("init-23 a module that another module file declares is not declared again", func(t *testing.T) {
		version := setupToolsVersion(t, setupInitialized(t))
		files := setupBareFiles()
		files["MODULE.bazel"] += "include(\"//:mine.MODULE.bazel\")\n"
		files["mine.MODULE.bazel"] = `bazel_dep(name = "gavel_tools_go", version = "` + version + `")` + "\n"
		root := setupRepository(t, files)

		result := setupRun(t, root, "init", "--from="+setupDeclarationFile(t, setupGoToolsDeclaration))

		require.Equal(t, 0, result.ExitCode, setupSaid(result))
		assert.NotContains(t, setupRead(t, root, ".gavel/gavel.MODULE.bazel"), "gavel_tools_go")
		assert.Contains(t, setupRead(t, root, "mine.MODULE.bazel"), "gavel_tools_go")

		plain := setupBareRepository(t)
		setupRun(t, plain, "init", "--from="+setupDeclarationFile(t, setupGoToolsDeclaration))
		assert.Contains(t, setupRead(t, plain, ".gavel/gavel.MODULE.bazel"), "gavel_tools_go")
	})

	t.Run("init-24 the proposed architecture.yml has only layers whose folders exist", func(t *testing.T) {
		root := setupBareRepository(t)

		result := setupRun(t, root, "init", "--from="+setupDeclarationFile(t, setupGoToolsDeclaration))

		require.Equal(t, 0, result.ExitCode, setupSaid(result))
		architecture := setupRead(t, root, ".gavel/architecture.yml")
		assert.Equal(t, []string{"application", "domain"}, setupLayersOf(architecture))
		assert.NotContains(t, architecture, "infrastructure")
		assert.NotContains(t, architecture, "userinterface")

		full := setupBareFiles()
		full["internal/infrastructure/db.go"] = "package infrastructure\n"
		full["internal/userinterface/http.go"] = "package userinterface\n"
		fullRoot := setupRepository(t, full)
		setupRun(t, fullRoot, "init", "--from="+setupDeclarationFile(t, setupGoToolsDeclaration))
		assert.Equal(t, []string{"application", "domain", "infrastructure", "userinterface"}, setupLayersOf(setupRead(t, fullRoot, ".gavel/architecture.yml")))
	})

	t.Run("init-27 a file that cannot be written ends init with exit code 1", func(t *testing.T) {
		root := setupBareRepository(t)
		setupReadOnly(t, root, ".bazelrc")

		result := setupRun(t, root, "init", "--from="+setupDeclarationFile(t, setupGoToolsDeclaration))

		assert.Equal(t, 1, result.ExitCode, setupSaid(result))
		assert.Contains(t, setupSaid(result), ".bazelrc")
		assert.Contains(t, setupSaid(result), "permission denied")

		require.NoError(t, os.Chmod(filepath.Join(root, ".bazelrc"), 0o644))
		writable := setupRun(t, root, "init", "--from="+setupDeclarationFile(t, setupGoToolsDeclaration))
		assert.Equal(t, 0, writable.ExitCode, setupSaid(writable))
	})

	t.Run("init-28 an empty --from is refused", func(t *testing.T) {
		root := setupInitialized(t)
		before := setupTree(t, root)

		result := setupRunWith(t, root, strings.NewReader("whatever\n"), "init", "--from", "")

		assert.Equal(t, 1, result.ExitCode, setupSaid(result))
		assert.Contains(t, setupSaid(result), "--from needs the path of the gavel.yaml to re-apply")
		assert.Empty(t, setupChanged(before, setupTree(t, root)))

		terminal := setupStartTerminal(t, root, "init", "--from", "")
		shown := terminal.endWithFailure(t)
		assert.Contains(t, shown, "--from needs the path of the gavel.yaml to re-apply")
		assert.NotContains(t, shown, "Identifies this workspace")
	})

	t.Run("init-29 init prints the name of every file it changed", func(t *testing.T) {
		root := setupBareRepository(t)
		before := setupTree(t, root)

		first := setupRun(t, root, "init", "--from="+setupDeclarationFile(t, setupGoToolsDeclaration))

		require.Equal(t, 0, first.ExitCode, setupSaid(first))
		var changedFiles []string
		for _, path := range setupChanged(before, setupTree(t, root)) {
			if !strings.HasSuffix(path, "/") {
				changedFiles = append(changedFiles, path)
			}
		}
		assert.Equal(t, changedFiles, setupWrittenInOutput(first.Stdout))
		assert.Len(t, changedFiles, 7)

		afterFirst := setupTree(t, root)
		version := setupToolsVersion(t, root)
		setupReplace(t, root, "MODULE.bazel", `bazel_dep(name = "gavel_tools", version = "`+version+`")`, `bazel_dep(name = "gavel_tools", version = "0.0.1")`)
		beforeSecond := setupTree(t, root)
		second := setupRun(t, root, "init", "--from=.gavel/gavel.yaml")
		require.Equal(t, 0, second.ExitCode, setupSaid(second))
		changedBySecond := setupChanged(beforeSecond, setupTree(t, root))
		assert.Equal(t, []string{"MODULE.bazel"}, changedBySecond)
		assert.Subset(t, setupWrittenInOutput(second.Stdout), changedBySecond)
		assert.NotEqual(t, afterFirst, beforeSecond)
	})

	t.Run("init-30 a replaced gavel.yaml keeps its permissions", func(t *testing.T) {
		root := setupInitialized(t)
		path := filepath.Join(root, ".gavel", "gavel.yaml")
		require.NoError(t, os.Chmod(path, 0o600))

		result := setupRun(t, root, "init", "--from="+setupDeclarationFile(t, setupOtherDeclaration))

		require.Equal(t, 0, result.ExitCode, setupSaid(result))
		assert.Equal(t, setupOtherDeclaration, setupRead(t, root, ".gavel/gavel.yaml"))
		info, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, fs.FileMode(0o600), info.Mode().Perm())
	})
}
