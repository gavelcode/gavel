//go:build e2e

package e2e_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const configPromiseCommandLimit = 30 * time.Second

const configPromiseHeader = `name: demo
projects:
  - name: a
    pattern: //app/...
    tooling:
      go: [golangci-lint]
`

const configPromiseHeaderWithArchtest = `name: demo
projects:
  - name: a
    pattern: //app/...
    tooling:
      go: [golangci-lint, archtest]
`

const configPromiseArchitecture = `layers:
  domain: ["internal/domain/..."]
  infrastructure: ["internal/infrastructure/..."]
rules:
  - name: domain-imports-nothing
    source: domain
    deny: [infrastructure]
`

type configPromiseRule struct {
	Subtype    string             `json:"subtype"`
	Strategy   string             `json:"strategy"`
	Thresholds map[string]float64 `json:"thresholds"`
	Unwritten  []string           `json:"unwritten_limits"`
}

type configPromiseProject struct {
	Name        string   `json:"name"`
	Pattern     string   `json:"pattern"`
	Languages   []string `json:"languages"`
	QualityGate struct {
		Rules []configPromiseRule `json:"rules"`
	} `json:"quality_gate"`
}

type configPromiseDocument struct {
	ConfigPath        string                 `json:"config_path"`
	Gavelspace        string                 `json:"gavelspace"`
	Server            string                 `json:"server"`
	Unjudgeable       []string               `json:"unjudgeable_projects"`
	ArchitectureStops string                 `json:"architecture_stops"`
	ArchitectureError string                 `json:"architecture_error"`
	Projects          []configPromiseProject `json:"projects"`
}

func (project configPromiseProject) rule(subtype string) (configPromiseRule, bool) {
	for _, rule := range project.QualityGate.Rules {
		if rule.Subtype == subtype {
			return rule, true
		}
	}
	return configPromiseRule{}, false
}

type configPromiseRepo struct {
	dir string
}

func newConfigPromiseRepo(t *testing.T, gavelYAML string) configPromiseRepo {
	t.Helper()
	repo := configPromiseRepo{dir: t.TempDir()}
	repo.write(t, "MODULE.bazel", "")
	repo.write(t, "internal/domain/domain.go", "package domain\n")
	repo.write(t, "internal/infrastructure/infrastructure.go", "package infrastructure\n")
	repo.write(t, ".gavel/gavel.yaml", gavelYAML)
	return repo
}

func (repo configPromiseRepo) write(t *testing.T, relative, content string) {
	t.Helper()
	path := filepath.Join(repo.dir, relative)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

func (repo configPromiseRepo) read(t *testing.T, relative string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repo.dir, relative))
	require.NoError(t, err)
	return string(data)
}

func (repo configPromiseRepo) run(t *testing.T, env []string, args ...string) gavelResult {
	t.Helper()
	return runConfigPromiseGavel(t, repo.dir, repo.dir, env, args...)
}

func runConfigPromiseGavel(t *testing.T, dir, workspace string, env []string, args ...string) gavelResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), configPromiseCommandLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, gavelBinary(t), args...)
	cmd.Dir = dir
	for _, variable := range os.Environ() {
		if !strings.HasPrefix(variable, "GAVEL_") && !strings.HasPrefix(variable, "BUILD_WORKSPACE_DIRECTORY=") {
			cmd.Env = append(cmd.Env, variable)
		}
	}
	cmd.Env = append(cmd.Env, env...)
	if workspace != "" {
		cmd.Env = append(cmd.Env, "BUILD_WORKSPACE_DIRECTORY="+workspace)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	exitCode := 0
	if err != nil {
		exitError, ok := err.(*exec.ExitError)
		require.True(t, ok, "gavel %s: %v", strings.Join(args, " "), err)
		exitCode = exitError.ExitCode()
	}
	return gavelResult{Stdout: stdout.String(), Stderr: stderr.String(), ExitCode: exitCode}
}

func configPromiseDocumentOf(t *testing.T, result gavelResult) configPromiseDocument {
	t.Helper()
	var document configPromiseDocument
	decoder := json.NewDecoder(strings.NewReader(result.Stdout))
	require.NoError(t, decoder.Decode(&document), "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
	require.False(t, decoder.More(), "one JSON document: %s", result.Stdout)
	return document
}

func configPromiseProjectNamed(t *testing.T, document configPromiseDocument, name string) configPromiseProject {
	t.Helper()
	for _, project := range document.Projects {
		if project.Name == name {
			return project
		}
	}
	t.Fatalf("no project %q in %+v", name, document.Projects)
	return configPromiseProject{}
}

func configPromiseRefused(t *testing.T, repo configPromiseRepo, wanted ...string) gavelResult {
	t.Helper()
	result := repo.run(t, nil, "config")
	assert.Equal(t, 1, result.ExitCode, "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
	assert.Empty(t, result.Stdout)
	for _, word := range wanted {
		assert.Contains(t, result.Stderr, word)
	}
	return result
}

func configPromiseAccepted(t *testing.T, repo configPromiseRepo) configPromiseDocument {
	t.Helper()
	result := repo.run(t, nil, "config")
	require.Equal(t, 0, result.ExitCode, "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
	return configPromiseDocumentOf(t, result)
}

const (
	configPromiseMistakeBody = "Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3x"
	configPromiseMistake     = "gav_" + configPromiseMistakeBody
	configPromiseHowToName   = `as in "team/app"`
	writtenThere             = "a Gavel token is written there"
)

type configPromiseReader struct {
	name string
	args []string
}

func (reader configPromiseReader) outputs() [][]string {
	if reader.name == "judge" || reader.name == "lint" {
		return [][]string{nil, {"--verbose"}, {"--json"}, {"--verbose", "--json"}}
	}
	return [][]string{nil, {"--verbose"}}
}

func configPromiseReaders() []configPromiseReader {
	return []configPromiseReader{
		{name: "config", args: []string{"config"}},
		{name: "validate", args: []string{"validate"}},
		{name: "projects", args: []string{"projects"}},
		{name: "judge", args: []string{"judge", "--dry-run", "--commit=c1", "--branch=main"}},
		{name: "lint", args: []string{"lint", "--no-baseline-update", "--commit=c1", "--branch=main", "--target-file=internal/domain/domain.go"}},
	}
}

func configPromiseLinkedTree(t *testing.T, root string) map[string]string {
	t.Helper()
	found := map[string]string{}
	require.NoError(t, filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		switch {
		case entry.Type()&os.ModeSymlink != 0:
			target, err := os.Readlink(path)
			found[relative] = "-> " + target
			return err
		case entry.IsDir():
			found[relative+"/"] = "dir"
		default:
			data, err := os.ReadFile(path)
			found[relative] = string(data)
			return err
		}
		return nil
	}))
	return found
}

func configPromiseSaid(result gavelResult) string {
	return result.Stdout + result.Stderr
}

func configPromiseQuoted(t *testing.T, name string) string {
	t.Helper()
	quoted, err := json.Marshal(name)
	require.NoError(t, err)
	return string(quoted)
}

func configPromiseDeclaring(t *testing.T, name string) string {
	t.Helper()
	return strings.Replace(configPromiseHeader, "- name: a\n", "- name: "+configPromiseQuoted(t, name)+"\n", 1)
}

func withGate(gate string) string {
	return configPromiseHeader + "    quality_gate:\n" + gate
}

func TestConfigPromises(t *testing.T) {
	t.Run("config-01 the server token is never printed, also when a broken file or a wrong argument quotes it", func(t *testing.T) {
		withServer := func(lines string) string {
			return strings.Replace(configPromiseHeader, "projects:", lines+"projects:", 1)
		}
		cases := map[string]struct {
			yaml   string
			args   []string
			wanted string
		}{
			"written as a key":               {yaml: configPromiseHeader + "    " + configPromiseMistake + ": x\n", wanted: writtenThere},
			"written as a key of the server": {yaml: withServer("server:\n  url: https://host.example\n  " + configPromiseMistake + ": x\n"), wanted: writtenThere},
			"as the address in the file":     {yaml: withServer("server:\n  url: " + configPromiseMistake + "\n"), wanted: writtenThere},
			"as --server":                    {yaml: configPromiseHeader, args: []string{"--server=" + configPromiseMistake}, wanted: "a Gavel token is written in the address"},
			"as --server after a scheme":     {yaml: configPromiseHeader, args: []string{"--server=https://" + configPromiseMistake + "@host.example"}, wanted: "a Gavel token is written in the address"},
			"as --server in a path":          {yaml: configPromiseHeader, args: []string{"--server=https://host.example/" + configPromiseMistake}, wanted: "a Gavel token is written in the address"},
			"as a value of the wrong kind":   {yaml: strings.Replace(configPromiseHeader, "pattern: //app/...", "pattern: ["+configPromiseMistake+"]", 1), wanted: writtenThere},
			"as the name of a tool":          {yaml: strings.Replace(configPromiseHeader, "golangci-lint", configPromiseMistake, 1), wanted: writtenThere},
			"as an alias in a value":         {yaml: strings.Replace(configPromiseHeader, "name: demo", "name: *"+configPromiseMistake, 1), wanted: writtenThere},
			"as an alias in the address":     {yaml: withServer("server:\n  url: *" + configPromiseMistake + "\n"), wanted: writtenThere},
			"as an alias in a key":           {yaml: configPromiseHeader + "    *" + configPromiseMistake + ": x\n", wanted: writtenThere},
			"as an alias in --server":        {yaml: configPromiseHeader, args: []string{"--server=*" + configPromiseMistake}, wanted: "a Gavel token is written in the address"},
			"in a comment":                   {yaml: configPromiseHeader + "# " + configPromiseMistake + "\n", wanted: writtenThere},
		}
		for name, scenario := range cases {
			repo := newConfigPromiseRepo(t, scenario.yaml)
			for _, reader := range configPromiseReaders() {
				if reader.name == "validate" && len(scenario.args) > 0 {
					continue
				}
				for _, extra := range reader.outputs() {
					args := append(append(append([]string{}, reader.args...), scenario.args...), extra...)
					result := repo.run(t, nil, args...)

					label := name + ": gavel " + strings.Join(args, " ")
					assert.NotContains(t, result.Stdout, configPromiseMistakeBody, label+" (stdout)")
					assert.NotContains(t, result.Stderr, configPromiseMistakeBody, label+" (stderr)")
					assert.NotContains(t, result.Stdout, configPromiseMistake, label+" (stdout)")
					assert.NotContains(t, result.Stderr, configPromiseMistake, label+" (stderr)")
					if scenario.wanted != "" && reader.name != "judge" && reader.name != "lint" {
						assert.Contains(t, configPromiseSaid(result), scenario.wanted, label)
					}
				}
			}
		}
	})

	t.Run("config-01 a token written in architecture.yml stops the reading and is never printed", func(t *testing.T) {
		repo := newConfigPromiseRepo(t, configPromiseHeaderWithArchtest)
		repo.write(t, ".gavel/architecture.yml", configPromiseArchitecture)
		require.Empty(t, configPromiseAccepted(t, repo).ArchitectureError)

		for name, architecture := range map[string]string{
			"as a denied layer":      strings.Replace(configPromiseArchitecture, "deny: [infrastructure]", "deny: ["+configPromiseMistake+"]", 1),
			"as the name of a rule":  strings.Replace(configPromiseArchitecture, "domain-imports-nothing", configPromiseMistake, 1),
			"as the name of a layer": strings.ReplaceAll(configPromiseArchitecture, "infrastructure", configPromiseMistake),
			"in a comment":           configPromiseArchitecture + "# " + configPromiseMistake + "\n",
			"in what ddd reads":      configPromiseArchitecture + "ddd:\n  anything: " + configPromiseMistake + "\n",
		} {
			repo.write(t, ".gavel/architecture.yml", architecture)
			assert.Contains(t, configPromiseAccepted(t, repo).ArchitectureError, writtenThere, name)
			for _, reader := range configPromiseReaders() {
				for _, extra := range reader.outputs() {
					args := append(append([]string{}, reader.args...), extra...)
					said := configPromiseSaid(repo.run(t, nil, args...))
					assert.NotContains(t, said, configPromiseMistakeBody, name+": gavel "+strings.Join(args, " "))
				}
			}
		}
	})

	t.Run("config-01 the key that is refused is still named when it is not a token, and a good file prints no token", func(t *testing.T) {
		misspelled := newConfigPromiseRepo(t, configPromiseHeader+"    qualty_gate: {}\n")
		configPromiseRefused(t, misspelled, `the key "qualty_gate" is not one this file knows`)

		alias := newConfigPromiseRepo(t, strings.Replace(configPromiseHeader, "name: demo", "name: *nobody", 1))
		configPromiseRefused(t, alias, "the alias *nobody is not defined anywhere", "a value that starts with * is an alias and must go between quotes")

		project := newConfigPromiseRepo(t, strings.Replace(configPromiseHeader, "name: a\n", "name: gav_api\n", 1))
		assert.Equal(t, "gav_api", configPromiseProjectNamed(t, configPromiseAccepted(t, project), "gav_api").Name)

		good := newConfigPromiseRepo(t, strings.Replace(configPromiseHeader, "projects:", "server:\n  url: https://host.example\n  token: "+configPromiseMistake+"\nprojects:", 1))
		for _, args := range [][]string{{"config"}, {"projects"}, {"config", "--verbose"}, {"config", "--token=" + configPromiseMistake}} {
			result := good.run(t, []string{"GAVEL_TOKEN=" + configPromiseMistake}, args...)
			assert.Equal(t, 0, result.ExitCode, strings.Join(args, " ")+"\n"+configPromiseSaid(result))
			assert.NotContains(t, configPromiseSaid(result), configPromiseMistakeBody, strings.Join(args, " "))
		}
	})

	t.Run("config-02 a misspelled key is refused and named", func(t *testing.T) {
		good := newConfigPromiseRepo(t, withGate("      findings: {max_error: 1}\n"))
		configPromiseAccepted(t, good)

		misspelled := newConfigPromiseRepo(t, strings.Replace(withGate("      findings: {max_error: 1}\n"), "quality_gate", "qualty_gate", 1))
		configPromiseRefused(t, misspelled, `"qualty_gate"`, "line 7")
	})

	t.Run("config-03 a tool the catalog does not have for the language is refused and the known ones are given", func(t *testing.T) {
		configPromiseAccepted(t, newConfigPromiseRepo(t, configPromiseHeader))

		repo := newConfigPromiseRepo(t, strings.Replace(configPromiseHeader, "golangci-lint", "golangci-lnt", 1))
		configPromiseRefused(t, repo, `"golangci-lnt"`, "known: golangci-lint, archtest, dddcheck")
	})

	t.Run("config-04 a language with an empty list of tools is refused", func(t *testing.T) {
		repo := newConfigPromiseRepo(t, strings.Replace(configPromiseHeader, "[golangci-lint]", "[]", 1))
		configPromiseRefused(t, repo, `language "go" must list at least one tool`)

		bare := newConfigPromiseRepo(t, strings.Replace(configPromiseHeader, " [golangci-lint]", "", 1))
		configPromiseRefused(t, bare, `language "go" must list at least one tool`)
	})

	t.Run("config-05 a coverage rule without min is refused and min 0 is accepted", func(t *testing.T) {
		for name, gate := range map[string]string{
			"nothing under it": "      coverage:\n",
			"an empty map":     "      coverage: {}\n",
			"only min_delta":   "      coverage:\n        min_delta: 1\n",
		} {
			repo := newConfigPromiseRepo(t, withGate(gate))
			result := configPromiseRefused(t, repo, `projects[0] "a"`, "coverage", `"min"`)
			assert.Contains(t, result.Stderr, "is required", name)
		}

		accepted := configPromiseAccepted(t, newConfigPromiseRepo(t, withGate("      coverage:\n        min: 0\n")))
		rule, found := configPromiseProjectNamed(t, accepted, "a").rule("coverage")
		require.True(t, found)
		assert.Equal(t, map[string]float64{"min": 0}, rule.Thresholds)
	})

	t.Run("config-06 a findings rule with nothing under it is shown as a rule that allows nothing", func(t *testing.T) {
		explicit := configPromiseAccepted(t, newConfigPromiseRepo(t, withGate("      findings: {max_error: 7, max_warning: 7, max_note: 7}\n")))
		explicitRule, found := configPromiseProjectNamed(t, explicit, "a").rule("findings")
		require.True(t, found)
		require.Equal(t, map[string]float64{"max_error": 7, "max_warning": 7, "max_note": 7}, explicitRule.Thresholds)

		for name, gate := range map[string]string{"nothing under it": "      findings:\n", "an empty map": "      findings: {}\n"} {
			document := configPromiseAccepted(t, newConfigPromiseRepo(t, withGate(gate)))
			rule, found := configPromiseProjectNamed(t, document, "a").rule("findings")
			require.True(t, found, name)
			assert.Equal(t, "zero_tolerance", rule.Strategy, name)
			assert.Empty(t, rule.Thresholds, name)
		}
	})

	t.Run("config-07 the severities that a findings rule does not write allow none", func(t *testing.T) {
		document := configPromiseAccepted(t, newConfigPromiseRepo(t, withGate("      findings:\n        max_warning: 5\n")))
		rule, found := configPromiseProjectNamed(t, document, "a").rule("findings")
		require.True(t, found)
		assert.Equal(t, map[string]float64{"max_warning": 5}, rule.Thresholds)
		assert.Equal(t, []string{"max_error", "max_note"}, rule.Unwritten)

		document = configPromiseAccepted(t, newConfigPromiseRepo(t, withGate("      findings:\n        max_error: 3\n")))
		rule, _ = configPromiseProjectNamed(t, document, "a").rule("findings")
		assert.Equal(t, map[string]float64{"max_error": 3}, rule.Thresholds)
		assert.Equal(t, []string{"max_note", "max_warning"}, rule.Unwritten)
	})

	t.Run("config-08 a quality gate with no rule under it is refused", func(t *testing.T) {
		for name, gate := range map[string]string{"an empty map": configPromiseHeader + "    quality_gate: {}\n", "nothing": configPromiseHeader + "    quality_gate:\n"} {
			repo := newConfigPromiseRepo(t, gate)
			configPromiseRefused(t, repo, `projects[0] "a"`, "quality_gate: has no rules")
			assert.NotEmpty(t, name)
		}

		withoutGate := configPromiseAccepted(t, newConfigPromiseRepo(t, configPromiseHeader))
		assert.Empty(t, configPromiseProjectNamed(t, withoutGate, "a").QualityGate.Rules)
	})

	t.Run("config-09 a rule left empty is not lost when two projects share the gate with an alias", func(t *testing.T) {
		shared := `name: demo
projects:
  - name: a
    pattern: //app/...
    tooling:
      go: [golangci-lint]
    quality_gate: &shared
      findings:
  - name: b
    pattern: //other/...
    tooling:
      go: [golangci-lint]
    quality_gate: *shared
`
		document := configPromiseAccepted(t, newConfigPromiseRepo(t, shared))

		require.Len(t, document.Projects, 2)
		for _, name := range []string{"a", "b"} {
			rule, found := configPromiseProjectNamed(t, document, name).rule("findings")
			require.True(t, found, name)
			assert.Equal(t, "zero_tolerance", rule.Strategy, name)
		}
	})

	t.Run("config-10 a limit that is not a whole number is refused where a whole number goes", func(t *testing.T) {
		repo := newConfigPromiseRepo(t, withGate("      findings:\n        max_error: 1.5\n"))
		configPromiseRefused(t, repo, `"max_error" must be a whole number`)

		whole := configPromiseAccepted(t, newConfigPromiseRepo(t, withGate("      findings:\n        max_error: 1\n")))
		rule, _ := configPromiseProjectNamed(t, whole, "a").rule("findings")
		assert.Equal(t, float64(1), rule.Thresholds["max_error"])
	})

	t.Run("config-11 a minimum of coverage below 0 or above 100 is refused", func(t *testing.T) {
		for _, rule := range []string{"coverage", "new_code_coverage"} {
			for _, value := range []string{"101", "-1"} {
				repo := newConfigPromiseRepo(t, withGate("      "+rule+":\n        min: "+value+"\n"))
				configPromiseRefused(t, repo, rule+": invalid gate policy rule", `"min" must be between 0 and 100`)
			}
			for _, value := range []string{"0", "100"} {
				document := configPromiseAccepted(t, newConfigPromiseRepo(t, withGate("      "+rule+":\n        min: "+value+"\n")))
				assert.Len(t, configPromiseProjectNamed(t, document, "a").QualityGate.Rules, 1, rule+" "+value)
			}
		}
	})

	t.Run("config-12 an exclude outside the pattern of its project is refused", func(t *testing.T) {
		inside := configPromiseAccepted(t, newConfigPromiseRepo(t, configPromiseHeader+"    exclude: [//app/gen/...]\n"))
		assert.Equal(t, "//app/...", configPromiseProjectNamed(t, inside, "a").Pattern)

		repo := newConfigPromiseRepo(t, configPromiseHeader+"    exclude: [//app-other/...]\n")
		configPromiseRefused(t, repo, `exclude "//app-other/..." must resolve within "//app/..."`)
	})

	t.Run("config-13 two projects whose names give the same key are refused and both are named", func(t *testing.T) {
		repo := newConfigPromiseRepo(t, `name: demo
projects:
  - name: My App
    pattern: //a/...
    tooling:
      go: [golangci-lint]
  - name: my-app
    pattern: //b/...
    tooling:
      go: [golangci-lint]
`)
		configPromiseRefused(t, repo, `"My App"`, `"my-app"`)

		distinct := strings.Replace(repo.read(t, ".gavel/gavel.yaml"), "name: my-app", "name: other-app", 1)
		repo.write(t, ".gavel/gavel.yaml", distinct)
		assert.Len(t, configPromiseAccepted(t, repo).Projects, 2)
	})

	t.Run("config-14 a project name never makes Gavel read or write outside .gavel", func(t *testing.T) {
		refused := []string{"../../x", "/abs", "./team", "team//app", "a/../b", "team/", "..", "."}

		for _, name := range refused {
			for _, reader := range configPromiseReaders() {
				root := setupInitialized(t)
				setupReplace(t, root, ".gavel/gavel.yaml", "name: api\n", "name: "+configPromiseQuoted(t, name)+"\n")
				setupWrite(t, root, "../keep", "outside\n")
				outer := filepath.Dir(root)
				before := setupTree(t, outer)

				result := setupRun(t, root, reader.args...)

				label := reader.name + " " + name
				assert.Equal(t, 1, result.ExitCode, label+"\n"+configPromiseSaid(result))
				assert.Contains(t, configPromiseSaid(result), `project "`+name+`"`, label)
				assert.Contains(t, configPromiseSaid(result), configPromiseHowToName, label)
				assert.Empty(t, setupChanged(before, setupTree(t, outer)), label)
			}

			declaration := filepath.Join(t.TempDir(), "declaration.yaml")
			require.NoError(t, os.WriteFile(declaration, []byte(configPromiseDeclaring(t, name)), 0o644))
			root := setupBareRepository(t)
			before := setupTree(t, root)

			result := setupRun(t, root, "init", "--from="+declaration)

			assert.Equal(t, 1, result.ExitCode, "init --from "+name+"\n"+setupSaid(result))
			assert.Contains(t, setupSaid(result), `project "`+name+`"`, name)
			assert.Contains(t, setupSaid(result), configPromiseHowToName, name)
			assert.Empty(t, setupChanged(before, setupTree(t, root)), name)
		}

		for _, name := range []string{"team/app", "a", "web app", "team/sub/app", "a.b/c..d"} {
			repo := newConfigPromiseRepo(t, configPromiseDeclaring(t, name))
			for _, reader := range configPromiseReaders()[:3] {
				result := repo.run(t, nil, reader.args...)
				assert.NotContains(t, configPromiseSaid(result), configPromiseHowToName, reader.name+" "+name)
			}
			assert.Equal(t, name, configPromiseProjectNamed(t, configPromiseAccepted(t, repo), name).Name)

			declaration := filepath.Join(t.TempDir(), "declaration.yaml")
			require.NoError(t, os.WriteFile(declaration, []byte(configPromiseDeclaring(t, name)), 0o644))
			root := setupBareRepository(t)
			result := setupRun(t, root, "init", "--from="+declaration)
			assert.Equal(t, 0, result.ExitCode, name+"\n"+setupSaid(result))
		}
	})

	t.Run("config-14 the name that init is answered goes through the same rule", func(t *testing.T) {
		root := setupBareRepository(t)
		before := setupTree(t, root)
		terminal := setupStartTerminal(t, root, "init")
		terminal.waitFor(t, "Identifies this workspace")
		terminal.send(t, strings.Repeat("\x7f", len(filepath.Base(root)))+"my-shop\r")
		terminal.waitFor(t, "A label for this project")
		terminal.send(t, "../../x\r")
		terminal.waitFor(t, "Bazel pattern")
		terminal.send(t, "//...\r")
		terminal.waitFor(t, "Languages for project 1")
		terminal.send(t, " ")
		terminal.send(t, "\r")
		terminal.waitFor(t, "Add another project?")
		terminal.send(t, "n")
		terminal.send(t, "\r")

		shown := terminal.endWithFailure(t)

		assert.Contains(t, shown, `project "../../x"`)
		assert.Contains(t, shown, configPromiseHowToName)
		assert.Empty(t, setupChanged(before, setupTree(t, root)))
	})

	t.Run("config-14 a folder of a project that a link leads to outside is neither read nor written", func(t *testing.T) {
		readers := [][]string{{"projects"}, {"validate"}, {"judge", "--dry-run", "--commit=c1", "--branch=main"}, {"lint", "--no-baseline-update", "--commit=c1", "--branch=main", "--target-file=internal/domain/domain.go"}}
		scene := func(t *testing.T, name string) (root, outside string) {
			root = setupInitialized(t)
			if name != "api" {
				setupReplace(t, root, ".gavel/gavel.yaml", "name: api\n", "name: "+name+"\n")
			}
			outside = filepath.Join(filepath.Dir(root), "outside")
			require.NoError(t, os.MkdirAll(outside, 0o755))
			setupWrite(t, root, "../outside/findings", "mine\n")
			setupWrite(t, root, "../outside/precious", "keep\n")
			return root, outside
		}

		for _, reader := range readers {
			root, outside := scene(t, "api")
			require.NoError(t, os.MkdirAll(filepath.Join(root, ".gavel", "baseline"), 0o755))
			require.NoError(t, os.Symlink(outside, filepath.Join(root, ".gavel", "baseline", "api")))
			before := configPromiseLinkedTree(t, filepath.Dir(root))

			result := setupRun(t, root, reader...)

			assert.NotEqual(t, 0, result.ExitCode, strings.Join(reader, " "))
			assert.Contains(t, configPromiseSaid(result), filepath.Join(".gavel", "baseline", "api"), strings.Join(reader, " "))
			assert.Contains(t, configPromiseSaid(result), "outside", strings.Join(reader, " "))
			assert.Empty(t, setupChanged(before, configPromiseLinkedTree(t, filepath.Dir(root))), strings.Join(reader, " "))
		}

		for _, reader := range readers {
			root, _ := scene(t, "up/x")
			require.NoError(t, os.MkdirAll(filepath.Join(root, ".gavel", "baseline"), 0o755))
			require.NoError(t, os.MkdirAll(filepath.Join(root, ".gavel", "results"), 0o755))
			require.NoError(t, os.Symlink("../..", filepath.Join(root, ".gavel", "baseline", "up")))
			require.NoError(t, os.Symlink("../..", filepath.Join(root, ".gavel", "results", "up")))
			before := configPromiseLinkedTree(t, filepath.Dir(root))

			result := setupRun(t, root, reader...)

			assert.NotEqual(t, 0, result.ExitCode, strings.Join(reader, " "))
			assert.Contains(t, configPromiseSaid(result), filepath.Join(".gavel", "baseline", "up"), strings.Join(reader, " "))
			assert.Empty(t, setupChanged(before, configPromiseLinkedTree(t, filepath.Dir(root))), strings.Join(reader, " "))
		}
	})

	t.Run("config-14 a gavel folder or a baseline folder that is a link itself still works", func(t *testing.T) {
		for name, link := range map[string]func(t *testing.T, root, real string){
			"the gavel folder": func(t *testing.T, root, real string) {
				require.NoError(t, os.Rename(filepath.Join(root, ".gavel"), real))
				require.NoError(t, os.Symlink(real, filepath.Join(root, ".gavel")))
			},
			"the baseline folder": func(t *testing.T, root, real string) {
				require.NoError(t, os.MkdirAll(filepath.Join(real, "api"), 0o755))
				require.NoError(t, os.WriteFile(filepath.Join(real, "api", "findings"), []byte("fp1\n"), 0o644))
				require.NoError(t, os.MkdirAll(filepath.Join(root, ".gavel"), 0o755))
				require.NoError(t, os.Symlink(real, filepath.Join(root, ".gavel", "baseline")))
			},
		} {
			root := setupInitialized(t)
			link(t, root, filepath.Join(t.TempDir(), "kept-elsewhere"))

			projects := setupRun(t, root, "projects")

			assert.Equal(t, 0, projects.ExitCode, name+"\n"+configPromiseSaid(projects))
			assert.Equal(t, 0, setupRun(t, root, "validate").ExitCode, name)
		}
	})

	t.Run("config-15 and config-16 a server address with a user or a password is refused and never printed", func(t *testing.T) {
		withURL := func(url string) string {
			return strings.Replace(configPromiseHeader, "projects:", "server:\n  url: "+url+"\nprojects:", 1)
		}
		clean := newConfigPromiseRepo(t, withURL("https://host.example"))
		assert.Equal(t, "https://host.example", configPromiseAccepted(t, clean).Server)

		for name, repoAndArgs := range map[string]struct {
			yaml string
			env  []string
			args []string
		}{
			"in the file":     {yaml: withURL("https://ana:secret@host.example")},
			"user only":       {yaml: withURL("https://ana@host.example")},
			"in --server":     {yaml: configPromiseHeader, args: []string{"--server=https://ana:secret@host.example"}},
			"in the variable": {yaml: configPromiseHeader, env: []string{"GAVEL_SERVER_URL=https://ana:secret@host.example"}},
		} {
			repo := newConfigPromiseRepo(t, repoAndArgs.yaml)
			result := repo.run(t, repoAndArgs.env, append([]string{"config"}, repoAndArgs.args...)...)
			assert.Equal(t, 1, result.ExitCode, name)
			assert.Contains(t, result.Stderr, "must not carry a user or a password", name)
			assert.NotContains(t, result.Stdout+result.Stderr, "secret", name)
			assert.Empty(t, result.Stdout, name)
		}
	})

	t.Run("config-17 an entry of bazel_config can only be the name of a config", func(t *testing.T) {
		withConfig := func(entry string) string {
			return strings.Replace(configPromiseHeader, "projects:", "bazel_config: ["+entry+"]\nprojects:", 1)
		}
		configPromiseAccepted(t, newConfigPromiseRepo(t, withConfig(`"remote"`)))

		for _, entry := range []string{`"remote --keep_going=0"`, `"-c"`, `"--output_base=/tmp/x"`, `""`, `"a=b"`} {
			repo := newConfigPromiseRepo(t, withConfig(entry))
			configPromiseRefused(t, repo, "bazel_config")
		}
	})

	t.Run("config-18 a key of architecture.yml that nothing reads is refused, except under ddd", func(t *testing.T) {
		repo := newConfigPromiseRepo(t, configPromiseHeaderWithArchtest)
		repo.write(t, ".gavel/architecture.yml", configPromiseArchitecture+"ddd:\n  anything_at_all: 3\n  nested:\n    whatever: [1]\n")
		withDDD := configPromiseAccepted(t, repo)
		assert.Empty(t, withDDD.ArchitectureError)
		assert.Empty(t, withDDD.Unjudgeable)

		repo.write(t, ".gavel/architecture.yml", configPromiseArchitecture+"detect_cycle: true\n")
		document := configPromiseAccepted(t, repo)
		assert.Contains(t, document.ArchitectureError, `the key "detect_cycle" is not one this file knows`)
		assert.Equal(t, []string{"a"}, document.Unjudgeable)
	})

	t.Run("config-19 a layer that matches no folder is refused by name", func(t *testing.T) {
		repo := newConfigPromiseRepo(t, configPromiseHeaderWithArchtest)
		repo.write(t, ".gavel/architecture.yml", configPromiseArchitecture)
		assert.Empty(t, configPromiseAccepted(t, repo).ArchitectureError)

		require.NoError(t, os.Rename(filepath.Join(repo.dir, "internal", "infrastructure"), filepath.Join(repo.dir, "internal", "infra")))
		document := configPromiseAccepted(t, repo)
		assert.Contains(t, document.ArchitectureError, "layers that match no folder of the repository: infrastructure (internal/infrastructure/...)")
		assert.NotContains(t, document.ArchitectureError, "domain (")
	})

	t.Run("config-20 a rule that names a layer that does not exist is refused", func(t *testing.T) {
		repo := newConfigPromiseRepo(t, configPromiseHeaderWithArchtest)
		repo.write(t, ".gavel/architecture.yml", configPromiseArchitecture)
		require.Empty(t, configPromiseAccepted(t, repo).ArchitectureError)

		repo.write(t, ".gavel/architecture.yml", strings.Replace(configPromiseArchitecture, "deny: [infrastructure]", "deny: [infrastucture]", 1))
		denied := configPromiseAccepted(t, repo)
		assert.Contains(t, denied.ArchitectureError, `rule "domain-imports-nothing" denies unknown layer "infrastucture"`)
		assert.Equal(t, []string{"a"}, denied.Unjudgeable)

		repo.write(t, ".gavel/architecture.yml", strings.Replace(configPromiseArchitecture, "source: domain", "source: domian", 1))
		sourced := configPromiseAccepted(t, repo)
		assert.Contains(t, sourced.ArchitectureError, `rule "domain-imports-nothing" references unknown source layer "domian"`)
		assert.Equal(t, []string{"a"}, sourced.Unjudgeable)
	})

	t.Run("config-21 two layers with the same pattern are refused and both are named", func(t *testing.T) {
		repo := newConfigPromiseRepo(t, configPromiseHeaderWithArchtest)
		repo.write(t, ".gavel/architecture.yml", strings.Replace(configPromiseArchitecture, `"internal/infrastructure/..."`, `"internal/domain/..."`, 1))

		document := configPromiseAccepted(t, repo)

		assert.Contains(t, document.ArchitectureError, `pattern "internal/domain/..." is claimed by the layers "domain" and "infrastructure"`)
		assert.Equal(t, []string{"a"}, document.Unjudgeable)
	})

	t.Run("config-22 archtest selected and no architecture.yml is said, with the project", func(t *testing.T) {
		repo := newConfigPromiseRepo(t, configPromiseHeaderWithArchtest)
		repo.write(t, ".gavel/architecture.yml", configPromiseArchitecture)
		require.Empty(t, configPromiseAccepted(t, repo).ArchitectureError)

		require.NoError(t, os.Remove(filepath.Join(repo.dir, ".gavel", "architecture.yml")))
		document := configPromiseAccepted(t, repo)

		assert.Contains(t, document.ArchitectureError, `it does not exist, and project "a" selects archtest`)
		assert.Equal(t, []string{"a"}, document.Unjudgeable)

		dddcheck := newConfigPromiseRepo(t, strings.Replace(configPromiseHeaderWithArchtest, "archtest", "dddcheck", 1))
		assert.Contains(t, configPromiseAccepted(t, dddcheck).ArchitectureError, `project "a" selects dddcheck`)
	})

	t.Run("config-23 an architecture.yml that cannot be used is said, not shown as a file without rules", func(t *testing.T) {
		repo := newConfigPromiseRepo(t, configPromiseHeaderWithArchtest)
		repo.write(t, ".gavel/architecture.yml", "layers: [\n")

		broken := configPromiseAccepted(t, repo)

		assert.Contains(t, broken.ArchitectureError, "parse architecture config: line 1: did not find expected node content")
		assert.NotEmpty(t, broken.ArchitectureStops)
		assert.Equal(t, []string{"a"}, broken.Unjudgeable)

		repo.write(t, ".gavel/architecture.yml", configPromiseArchitecture)
		good := configPromiseAccepted(t, repo)
		assert.Empty(t, good.ArchitectureError)
		assert.Empty(t, good.Unjudgeable)
	})

	t.Run("config-24 a second YAML document is refused in gavel.yaml and in architecture.yml", func(t *testing.T) {
		second := configPromiseHeader + "---\nname: other\nprojects:\n  - name: b\n    pattern: //b/...\n"
		configPromiseRefused(t, newConfigPromiseRepo(t, second), "the file holds a second YAML document")

		repo := newConfigPromiseRepo(t, configPromiseHeaderWithArchtest)
		repo.write(t, ".gavel/architecture.yml", configPromiseArchitecture+"---\nlayers: {}\n")
		document := configPromiseAccepted(t, repo)
		assert.Contains(t, document.ArchitectureError, "the file holds a second YAML document")
		assert.Equal(t, []string{"a"}, document.Unjudgeable)
	})

	t.Run("config-25 a gavel.yaml that is not there or cannot be read ends with 1", func(t *testing.T) {
		repo := newConfigPromiseRepo(t, configPromiseHeader)
		require.Equal(t, 0, repo.run(t, nil, "config").ExitCode)

		require.NoError(t, os.Rename(filepath.Join(repo.dir, ".gavel", "gavel.yaml"), filepath.Join(repo.dir, ".gavel", "gavel.yml")))
		missing := repo.run(t, nil, "config")
		assert.Equal(t, 1, missing.ExitCode)
		assert.Empty(t, missing.Stdout)
		assert.Contains(t, missing.Stderr, ".gavel/gavel.yaml not found")

		repo.write(t, ".gavel/gavel.yaml", "")
		empty := repo.run(t, nil, "config")
		assert.Equal(t, 1, empty.ExitCode)
		assert.Empty(t, empty.Stdout)
		assert.NotEmpty(t, empty.Stderr)
	})

	t.Run("config-26 a good file gives one JSON document that agrees with the file", func(t *testing.T) {
		repo := newConfigPromiseRepo(t, `name: ledger
server:
  url: https://gavel.example.com
projects:
  - name: payments
    pattern: //payments/...
    tooling:
      go: [golangci-lint]
    quality_gate:
      findings:
        max_error: 2
        max_warning: 9
      coverage:
        min: 55
  - name: web
    pattern: //web/...
    tooling:
      go: [golangci-lint]
`)
		result := repo.run(t, nil, "config")
		require.Equal(t, 0, result.ExitCode, result.Stderr)
		document := configPromiseDocumentOf(t, result)

		assert.Equal(t, "ledger", document.Gavelspace)
		assert.Equal(t, "https://gavel.example.com", document.Server)
		assert.Equal(t, evaluatedPath(t, filepath.Join(repo.dir, ".gavel", "gavel.yaml")), evaluatedPath(t, document.ConfigPath))
		require.Len(t, document.Projects, 2)
		payments := configPromiseProjectNamed(t, document, "payments")
		assert.Equal(t, "//payments/...", payments.Pattern)
		assert.Equal(t, []string{"go"}, payments.Languages)
		assert.Equal(t, []configPromiseRule{
			{Subtype: "findings", Strategy: "count_by_severity", Thresholds: map[string]float64{"max_error": 2, "max_warning": 9}, Unwritten: []string{"max_note"}},
			{Subtype: "coverage", Strategy: "min_percentage", Thresholds: map[string]float64{"min": 55}},
		}, payments.QualityGate.Rules)
		web := configPromiseProjectNamed(t, document, "web")
		assert.Equal(t, "//web/...", web.Pattern)
		assert.Empty(t, web.QualityGate.Rules)
	})

	t.Run("config-27 the server named is --server, then GAVEL_SERVER_URL, then server.url", func(t *testing.T) {
		withURL := strings.Replace(configPromiseHeader, "projects:", "server:\n  url: http://from-the-file.example\nprojects:", 1)
		repo := newConfigPromiseRepo(t, withURL)
		environment := []string{"GAVEL_SERVER_URL=http://from-the-variable.example"}

		serverOf := func(env []string, args ...string) string {
			result := repo.run(t, env, append([]string{"config"}, args...)...)
			require.Equal(t, 0, result.ExitCode, result.Stderr)
			return configPromiseDocumentOf(t, result).Server
		}

		assert.Equal(t, "http://from-the-flag.example", serverOf(environment, "--server=http://from-the-flag.example"))
		assert.Equal(t, "http://from-the-variable.example", serverOf(environment))
		assert.Equal(t, "http://from-the-file.example", serverOf(nil))
	})

	t.Run("config-28 gavel config prints the layers like gavel projects, a library marked", func(t *testing.T) {
		repo := newConfigPromiseRepo(t, configPromiseHeaderWithArchtest)
		repo.write(t, ".gavel/architecture.yml", `layers:
  domain: ["internal/domain/..."]
  infrastructure: ["internal/infrastructure/..."]
  sql: ["database/sql/..."]
rules:
  - name: domain-imports-nothing
    source: domain
    deny: [infrastructure, sql]
`)
		rawArchitecture := func(command string) map[string]any {
			result := repo.run(t, nil, command)
			require.Equal(t, 0, result.ExitCode, command+": "+result.Stderr)
			var document map[string]any
			require.NoError(t, json.Unmarshal([]byte(result.Stdout), &document), result.Stdout)
			architecture, found := document["architecture"].(map[string]any)
			require.True(t, found, command+" prints no architecture: "+result.Stdout)
			return architecture
		}

		fromConfig := rawArchitecture("config")
		fromProjects := rawArchitecture("projects")

		assert.Equal(t, fromProjects, fromConfig)
		layers := fromConfig["layers"].([]any)
		require.Len(t, layers, 3)
		libraries := map[string]any{}
		for _, layer := range layers {
			entry := layer.(map[string]any)
			libraries[entry["name"].(string)] = entry["library"]
		}
		assert.Equal(t, true, libraries["sql"])
		assert.Nil(t, libraries["domain"])
		assert.Nil(t, libraries["infrastructure"])

		require.NoError(t, os.Remove(filepath.Join(repo.dir, ".gavel", "architecture.yml")))
		result := repo.run(t, nil, "config")
		require.Equal(t, 0, result.ExitCode, result.Stderr)
		assert.NotContains(t, result.Stdout, `"architecture":`)
	})

	t.Run("config-29 a filter of coverage_options that Bazel would not accept is refused", func(t *testing.T) {
		withFilter := func(filter string) string {
			return configPromiseHeader + "    coverage_options:\n      test_size_filters: \"" + filter + "\"\n"
		}
		configPromiseAccepted(t, newConfigPromiseRepo(t, withFilter("small,-large")))

		repo := newConfigPromiseRepo(t, withFilter("small, big"))
		configPromiseRefused(t, repo, "test_size_filters", `" big"`)
	})

	t.Run("config-30 a workspace name over 100 characters, with a control character, or . or .. is refused", func(t *testing.T) {
		named := func(name string) string {
			return strings.Replace(configPromiseHeader, "name: demo", "name: "+name, 1)
		}
		configPromiseAccepted(t, newConfigPromiseRepo(t, named(strings.Repeat("x", 100))))

		cases := map[string]string{
			"101 characters": strings.Repeat("x", 101),
			"a tab":          `"a\tb"`,
			"a dot":          `"."`,
			"two dots":       `".."`,
		}
		wanted := map[string]string{
			"101 characters": "more than 100 characters",
			"a tab":          "has a control character",
			"a dot":          `must not be "."`,
			"two dots":       `must not be ".."`,
		}
		for name, value := range cases {
			configPromiseRefused(t, newConfigPromiseRepo(t, named(value)), "invalid gavelspace", wanted[name])
		}
	})
}

func evaluatedPath(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	require.NoError(t, err)
	return resolved
}
