//go:build e2e

package e2e_test

import (
	"encoding/json"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const projectsPromiseGavelYAML = `name: demo
server:
  url: http://from-the-file.example
projects:
  - name: One App
    pattern: //one/...
    tooling:
      go: [golangci-lint, archtest]
    quality_gate:
      findings:
        max_error: 2
        max_warning: 9
      coverage:
        min: 55
  - name: two
    pattern: //two/...
    tooling:
      go: [golangci-lint]
  - name: three
    pattern: //three/...
    tooling:
      go: [golangci-lint, archtest]
    quality_gate:
      architecture_violations:
        max: 1
`

type projectsPromiseBaseline struct {
	Known           bool `json:"known"`
	FindingsKnown   bool `json:"findings_known"`
	ViolationsKnown bool `json:"violations_known"`
	FindingsCount   int  `json:"findings_count"`
	ViolationsCount int  `json:"violations_count"`
}

type projectsPromiseProject struct {
	Name          string                  `json:"name"`
	Pattern       string                  `json:"pattern"`
	Baseline      projectsPromiseBaseline `json:"baseline"`
	BaselineError string                  `json:"baseline_error"`
	QualityGate   struct {
		Rules []configPromiseRule `json:"rules"`
	} `json:"quality_gate"`
}

type projectsPromiseDocument struct {
	Server            string                   `json:"server"`
	Projects          []projectsPromiseProject `json:"projects"`
	Unjudgeable       []string                 `json:"unjudgeable_projects"`
	ArchitectureStops string                   `json:"architecture_stops"`
	ArchitectureError string                   `json:"architecture_error"`
	Architecture      *struct {
		Layers []struct {
			Name     string   `json:"name"`
			Patterns []string `json:"patterns"`
		} `json:"layers"`
		DenyRules []struct {
			Name   string   `json:"name"`
			Source string   `json:"source"`
			Deny   []string `json:"deny"`
		} `json:"deny_rules"`
	} `json:"architecture"`
}

func projectsPromiseDocumentOf(t *testing.T, result gavelResult) projectsPromiseDocument {
	t.Helper()
	var document projectsPromiseDocument
	decoder := json.NewDecoder(strings.NewReader(result.Stdout))
	require.NoError(t, decoder.Decode(&document), "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
	require.False(t, decoder.More(), "one JSON document: %s", result.Stdout)
	return document
}

func (document projectsPromiseDocument) project(t *testing.T, name string) projectsPromiseProject {
	t.Helper()
	for _, project := range document.Projects {
		if project.Name == name {
			return project
		}
	}
	t.Fatalf("no project %q in %+v", name, document.Projects)
	return projectsPromiseProject{}
}

func projectsPromiseRepo(t *testing.T) configPromiseRepo {
	t.Helper()
	repo := newConfigPromiseRepo(t, projectsPromiseGavelYAML)
	repo.write(t, ".gavel/architecture.yml", configPromiseArchitecture)
	repo.write(t, ".gavel/baseline/One App/findings", "f1\tgolangci-lint\ta.go\nf2\tgolangci-lint\tb.go\nf3\tgolangci-lint\tc.go\nf4\tgolangci-lint\td.go\n")
	repo.write(t, ".gavel/baseline/One App/architecture", "v1\nv2\n")
	repo.write(t, ".gavel/baseline/two/findings", "")
	repo.write(t, ".gavel/baseline/two/architecture", "")
	return repo
}

func projectsPromiseListed(t *testing.T, repo configPromiseRepo, env []string, args ...string) (projectsPromiseDocument, gavelResult) {
	t.Helper()
	result := repo.run(t, env, append([]string{"projects"}, args...)...)
	return projectsPromiseDocumentOf(t, result), result
}

func projectsPromiseFiles(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	require.NoError(t, filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if entry.IsDir() {
			files[relative+"/"] = info.Mode().String()
			return nil
		}
		data, err := os.ReadFile(path)
		files[relative] = info.Mode().String() + " " + string(data)
		return err
	}))
	return files
}

const projectsPromiseConflict = "<<<<<<< HEAD\nf1\n=======\nf2\n>>>>>>> feat\n"

func TestProjectsPromises(t *testing.T) {
	t.Run("projects-01 a baseline that cannot be read prints no count, whichever of its files it is", func(t *testing.T) {
		baselineOf := func(t *testing.T, result gavelResult, name string) map[string]any {
			t.Helper()
			var document struct {
				Projects []map[string]any `json:"projects"`
			}
			require.NoError(t, json.Unmarshal([]byte(result.Stdout), &document), result.Stdout)
			for _, project := range document.Projects {
				if project["name"] == name {
					return project
				}
			}
			t.Fatalf("no project %q in %s", name, result.Stdout)
			return nil
		}
		for file, damaged := range map[string]string{
			"findings":      projectsPromiseConflict,
			"architecture":  projectsPromiseConflict,
			"coverage.json": "{not json",
		} {
			t.Run(file, func(t *testing.T) {
				repo := projectsPromiseRepo(t)
				repo.write(t, ".gavel/baseline/two/coverage.json", `{"percent":50}`)
				repo.write(t, ".gavel/baseline/two/"+file, damaged)

				result := repo.run(t, nil, "projects")

				broken := baselineOf(t, result, "two")
				require.NotEmpty(t, broken["baseline_error"], "the baseline of two must be told unreadable: "+result.Stdout)
				baseline := broken["baseline"].(map[string]any)
				assert.Equal(t, false, baseline["known"])
				assert.NotContains(t, baseline, "findings_count")
				assert.NotContains(t, baseline, "violations_count")

				good := baselineOf(t, result, "One App")["baseline"].(map[string]any)
				assert.Equal(t, float64(4), good["findings_count"])
				assert.Equal(t, float64(2), good["violations_count"])
			})
		}

		t.Run("a baseline of 0 says 0, and a kind that was never recorded says no number", func(t *testing.T) {
			repo := projectsPromiseRepo(t)
			result := repo.run(t, nil, "projects")

			empty := baselineOf(t, result, "two")["baseline"].(map[string]any)
			assert.Equal(t, float64(0), empty["findings_count"])
			assert.Equal(t, float64(0), empty["violations_count"])
			never := baselineOf(t, result, "three")["baseline"].(map[string]any)
			assert.NotContains(t, never, "findings_count")
			assert.NotContains(t, never, "violations_count")
		})
	})

	t.Run("projects-13 a rule has the name and the limits that gavel.yaml writes, in projects and in config", func(t *testing.T) {
		repo := newConfigPromiseRepo(t, `name: demo
projects:
  - name: a
    pattern: //app/...
    tooling:
      go: [golangci-lint, archtest]
    quality_gate:
      findings:
        max_warning: 5
      coverage:
        min: 55
        min_delta: 1
      architecture_violations:
        max: 0
  - name: b
    pattern: //b/...
    tooling:
      go: [golangci-lint]
    quality_gate:
      findings:
        max_error: 0
        max_warning: 2
        max_note: 3
  - name: c
    pattern: //c/...
    tooling:
      go: [golangci-lint]
    quality_gate:
      findings:
`)
		type rule struct {
			Rule      string             `json:"subtype"`
			Limits    map[string]float64 `json:"thresholds"`
			Unwritten []string           `json:"unwritten_limits"`
		}
		for _, command := range []string{"projects", "config"} {
			result := repo.run(t, nil, command)
			require.Equal(t, 0, result.ExitCode, command+": "+result.Stderr)
			var document struct {
				Projects []struct {
					Name        string `json:"name"`
					QualityGate struct {
						Rules []rule `json:"rules"`
					} `json:"quality_gate"`
				} `json:"projects"`
			}
			require.NoError(t, json.Unmarshal([]byte(result.Stdout), &document), result.Stdout)
			rules := map[string][]rule{}
			for _, project := range document.Projects {
				rules[project.Name] = project.QualityGate.Rules
			}

			assert.Equal(t, []rule{
				{Rule: "findings", Limits: map[string]float64{"max_warning": 5}, Unwritten: []string{"max_error", "max_note"}},
				{Rule: "coverage", Limits: map[string]float64{"min": 55}},
				{Rule: "architecture_violations", Limits: map[string]float64{"max": 0}},
			}, rules["a"], command)
			assert.Equal(t, []rule{{Rule: "findings", Limits: map[string]float64{"max_error": 0, "max_warning": 2, "max_note": 3}}}, rules["b"], command+": a limit written as 0 stays 0")
			assert.Equal(t, []rule{{Rule: "findings"}}, rules["c"], command+": a rule with nothing written lists no limit")
			assert.NotContains(t, result.Stdout, "code_quality", command)
			assert.NotContains(t, result.Stdout, `"subtype": "architecture"`, command)
		}
	})

	t.Run("projects-02 projects-11 and projects-12 a baseline that cannot be read ends with 1 and leaves the other projects as they were", func(t *testing.T) {
		repo := projectsPromiseRepo(t)
		before, good := projectsPromiseListed(t, repo, nil)
		require.Equal(t, 0, good.ExitCode, good.Stderr)
		require.Empty(t, good.Stderr)
		require.Equal(t, 4, before.project(t, "One App").Baseline.FindingsCount)

		repo.write(t, ".gavel/baseline/two/findings", projectsPromiseConflict)
		after, broken := projectsPromiseListed(t, repo, nil)

		assert.Equal(t, 1, broken.ExitCode)
		assert.Contains(t, broken.Stderr, filepath.Join(".gavel", "baseline", "two", "findings"))
		assert.Contains(t, broken.Stderr, "line 1 is a merge conflict marker")
		assert.NotEmpty(t, after.project(t, "two").BaselineError)
		assert.Empty(t, after.project(t, "One App").BaselineError)
		assert.Equal(t, before.project(t, "One App"), after.project(t, "One App"))
		assert.Equal(t, before.project(t, "three"), after.project(t, "three"))
		var names []string
		for _, project := range after.Projects {
			names = append(names, project.Name)
		}
		assert.Equal(t, []string{"One App", "two", "three"}, names)
		assert.Equal(t, []string{"One App", "two", "three"}, projectsPromiseNames(before))
	})

	t.Run("projects-03 a project without a baseline is not a project with a clean one", func(t *testing.T) {
		repo := projectsPromiseRepo(t)

		document, result := projectsPromiseListed(t, repo, nil)

		require.Equal(t, 0, result.ExitCode, result.Stderr)
		empty := document.project(t, "two").Baseline
		none := document.project(t, "three").Baseline
		assert.True(t, empty.Known)
		assert.True(t, empty.FindingsKnown)
		assert.Zero(t, empty.FindingsCount)
		assert.False(t, none.Known)
		assert.False(t, none.FindingsKnown)
		assert.Zero(t, none.FindingsCount)
	})

	t.Run("projects-04 and projects-05 a baseline that never looked at the architecture or at the findings says so", func(t *testing.T) {
		repo := projectsPromiseRepo(t)
		document, _ := projectsPromiseListed(t, repo, nil)
		require.True(t, document.project(t, "One App").Baseline.FindingsKnown)
		require.True(t, document.project(t, "One App").Baseline.ViolationsKnown)
		require.Equal(t, 2, document.project(t, "One App").Baseline.ViolationsCount)

		architecture := filepath.Join(repo.dir, ".gavel", "baseline", "One App", "architecture")
		saved, err := os.ReadFile(architecture)
		require.NoError(t, err)
		require.NoError(t, os.Remove(architecture))
		withoutArchitecture, result := projectsPromiseListed(t, repo, nil)
		require.Equal(t, 0, result.ExitCode, result.Stderr)
		baseline := withoutArchitecture.project(t, "One App").Baseline
		assert.False(t, baseline.ViolationsKnown)
		assert.True(t, baseline.FindingsKnown)
		assert.Equal(t, 4, baseline.FindingsCount)

		require.NoError(t, os.WriteFile(architecture, saved, 0o644))
		require.NoError(t, os.Remove(filepath.Join(repo.dir, ".gavel", "baseline", "One App", "findings")))
		withoutFindings, result := projectsPromiseListed(t, repo, nil)
		require.Equal(t, 0, result.ExitCode, result.Stderr)
		baseline = withoutFindings.project(t, "One App").Baseline
		assert.False(t, baseline.FindingsKnown)
		assert.True(t, baseline.ViolationsKnown)
		assert.Equal(t, 2, baseline.ViolationsCount)
	})

	t.Run("projects-06 it never prints the server token, in the output or in the errors", func(t *testing.T) {
		repo := projectsPromiseRepo(t)
		repo.write(t, ".gavel/gavel.yaml", strings.Replace(projectsPromiseGavelYAML, "  url: http://from-the-file.example\n", "  url: http://from-the-file.example\n  token: gav_in_the_file_7421\n", 1))
		repo.write(t, ".gavel/baseline/two/findings", projectsPromiseConflict)

		scenes := map[string]struct {
			env  []string
			args []string
		}{
			"the file":   {},
			"variable":   {env: []string{"GAVEL_TOKEN=gav_in_the_variable_7421"}},
			"flag":       {args: []string{"--token=gav_in_the_flag_7421"}},
			"verbose":    {args: []string{"--verbose", "--token=gav_in_the_flag_7421"}},
			"all of it":  {env: []string{"GAVEL_TOKEN=gav_in_the_variable_7421"}, args: []string{"--token=gav_in_the_flag_7421", "--verbose"}},
			"the server": {args: []string{"--server=http://from-the-flag.example"}},
		}
		for name, scene := range scenes {
			result := repo.run(t, scene.env, append([]string{"projects"}, scene.args...)...)
			assert.Equal(t, 1, result.ExitCode, name)
			assert.Contains(t, result.Stdout, `"server"`, name)
			assert.Contains(t, result.Stderr, "merge conflict marker", name)
			assert.NotContains(t, result.Stdout+result.Stderr, "gav_in_the", name)
			assert.NotContains(t, result.Stdout+result.Stderr, "7421", name)
		}
	})

	t.Run("projects-07 projects-08 and projects-17 an architecture.yml that is missing or cannot be used lists the projects it stops and says why", func(t *testing.T) {
		repo := projectsPromiseRepo(t)
		good, _ := projectsPromiseListed(t, repo, nil)
		require.Empty(t, good.Unjudgeable)
		everyProject := make([]string, 0, len(good.Projects))
		for _, project := range good.Projects {
			everyProject = append(everyProject, project.Name)
		}
		require.Greater(t, len(everyProject), 2)
		require.Empty(t, good.ArchitectureError)
		require.Empty(t, good.ArchitectureStops)

		architecture := filepath.Join(repo.dir, ".gavel", "architecture.yml")
		require.NoError(t, os.Remove(architecture))
		missing, result := projectsPromiseListed(t, repo, nil)
		assert.Equal(t, 0, result.ExitCode)
		assert.Equal(t, []string{"One App", "three"}, missing.Unjudgeable)
		assert.Contains(t, missing.ArchitectureError, `projects "One App", "three" select archtest`)
		assert.Contains(t, missing.ArchitectureStops, "gavel judge does not run for One App, three until it is fixed")
		assert.Nil(t, missing.Architecture)

		repo.write(t, ".gavel/architecture.yml", "layers: [\n")
		broken, _ := projectsPromiseListed(t, repo, nil)
		assert.Equal(t, everyProject, broken.Unjudgeable)
		assert.Contains(t, broken.ArchitectureError, "line 1: did not find expected node content")
		assert.Nil(t, broken.Architecture)

		repo.write(t, ".gavel/architecture.yml", configPromiseArchitecture)
		require.NoError(t, os.Chmod(architecture, 0o000))
		t.Cleanup(func() { _ = os.Chmod(architecture, 0o644) })
		unreadable, _ := projectsPromiseListed(t, repo, nil)
		assert.Contains(t, unreadable.ArchitectureError, "permission denied")
		assert.Nil(t, unreadable.Architecture)
		assert.Equal(t, everyProject, unreadable.Unjudgeable)
	})

	t.Run("projects-09 it changes no file, also with a broken baseline", func(t *testing.T) {
		repo := projectsPromiseRepo(t)
		repo.write(t, ".gavel/baseline/three/findings", projectsPromiseConflict)
		before := projectsPromiseFiles(t, repo.dir)
		require.Contains(t, before, filepath.Join(".gavel", "baseline", "three", "findings"))

		broken := repo.run(t, nil, "projects")
		afterBroken := projectsPromiseFiles(t, repo.dir)
		require.NoError(t, os.Remove(filepath.Join(repo.dir, ".gavel", "baseline", "three", "findings")))
		unbroken := projectsPromiseFiles(t, repo.dir)
		good := repo.run(t, nil, "projects")

		assert.Equal(t, 1, broken.ExitCode)
		assert.Equal(t, 0, good.ExitCode)
		assert.Equal(t, before, afterBroken)
		assert.Equal(t, unbroken, projectsPromiseFiles(t, repo.dir))
	})

	t.Run("projects-10 a gavel.yaml that is missing or wrong ends with 1, a message and no list", func(t *testing.T) {
		repo := projectsPromiseRepo(t)
		require.Equal(t, 0, repo.run(t, nil, "projects").ExitCode)

		repo.write(t, ".gavel/gavel.yaml", strings.Replace(projectsPromiseGavelYAML, "name: One App", "nam: One App", 1))
		wrong := repo.run(t, nil, "projects")
		require.NoError(t, os.Rename(filepath.Join(repo.dir, ".gavel", "gavel.yaml"), filepath.Join(repo.dir, ".gavel", "gavel.yml")))
		missing := repo.run(t, nil, "projects")

		for name, result := range map[string]gavelResult{"wrong": wrong, "missing": missing} {
			assert.Equal(t, 1, result.ExitCode, name)
			assert.Empty(t, result.Stdout, name)
			assert.NotEmpty(t, result.Stderr, name)
		}
		assert.Contains(t, wrong.Stderr, `"nam"`)
		assert.Contains(t, missing.Stderr, ".gavel/gavel.yaml not found")
	})

	t.Run("projects-14 the number of accepted findings is the number of entries of the findings file, and the same for architecture", func(t *testing.T) {
		repo := projectsPromiseRepo(t)
		findings := repo.read(t, ".gavel/baseline/One App/findings")
		architecture := repo.read(t, ".gavel/baseline/One App/architecture")
		require.Equal(t, 4, strings.Count(findings, "\n"))
		require.Equal(t, 2, strings.Count(architecture, "\n"))

		document, _ := projectsPromiseListed(t, repo, nil)
		assert.Equal(t, 4, document.project(t, "One App").Baseline.FindingsCount)
		assert.Equal(t, 2, document.project(t, "One App").Baseline.ViolationsCount)

		repo.write(t, ".gavel/baseline/One App/findings", findings+"f5\tgolangci-lint\te.go\n")
		repo.write(t, ".gavel/baseline/One App/architecture", architecture+"v3\nv4\nv5\n")
		document, _ = projectsPromiseListed(t, repo, nil)
		assert.Equal(t, 5, document.project(t, "One App").Baseline.FindingsCount)
		assert.Equal(t, 5, document.project(t, "One App").Baseline.ViolationsCount)
	})

	t.Run("projects-15 the limits have the names that gavel.yaml uses, in projects and in config", func(t *testing.T) {
		repo := projectsPromiseRepo(t)

		projects := repo.run(t, nil, "projects")
		config := repo.run(t, nil, "config")

		for name, result := range map[string]gavelResult{"projects": projects, "config": config} {
			require.Equal(t, 0, result.ExitCode, name)
			for _, limit := range []string{`"max_error": 2`, `"max_warning": 9`, `"min": 55`} {
				assert.Contains(t, result.Stdout, limit, name)
			}
			assert.NotContains(t, result.Stdout, "maxError", name)
			assert.NotContains(t, result.Stdout, "MaxError", name)
		}
	})

	t.Run("projects-16 with an architecture.yml the output has its policy, and without it there is none", func(t *testing.T) {
		repo := projectsPromiseRepo(t)

		with, _ := projectsPromiseListed(t, repo, nil)

		require.NotNil(t, with.Architecture)
		require.Len(t, with.Architecture.Layers, 2)
		assert.Equal(t, "domain", with.Architecture.Layers[0].Name)
		assert.Equal(t, []string{"internal/domain/..."}, with.Architecture.Layers[0].Patterns)
		assert.Equal(t, "infrastructure", with.Architecture.Layers[1].Name)
		require.Len(t, with.Architecture.DenyRules, 1)
		assert.Equal(t, "domain", with.Architecture.DenyRules[0].Source)
		assert.Equal(t, []string{"infrastructure"}, with.Architecture.DenyRules[0].Deny)

		require.NoError(t, os.Remove(filepath.Join(repo.dir, ".gavel", "architecture.yml")))
		without, _ := projectsPromiseListed(t, repo, nil)
		assert.Nil(t, without.Architecture)
	})

	t.Run("projects-17 the run that the output says is stopped does stop", func(t *testing.T) {
		workspace := sharedWorkspace(t)
		changedFile(t, workspace, ".gavel/architecture.yml", "layers: [\n")

		listed := runConfigPromiseGavel(t, workspace, workspace, nil, "projects")
		judged := runConfigPromiseGavel(t, workspace, workspace, nil, "judge", "--commit=c1", "--branch=main", "--no-baseline-update")

		document := projectsPromiseDocumentOf(t, listed)
		assert.Equal(t, []string{"api-gateway"}, document.Unjudgeable)
		assert.Equal(t, "gavel judge does not run for any project until it is fixed", document.ArchitectureStops)
		assert.Contains(t, document.ArchitectureError, "line 1: did not find expected node content")
		assert.Equal(t, 1, judged.ExitCode, "stdout: %s", judged.Stdout)
		assert.Contains(t, judged.Stderr, "line 1: did not find expected node content")
		assert.NotContains(t, judged.Stdout, "VERDICT")
	})

	t.Run("projects-18 it never contacts the server, and neither does config", func(t *testing.T) {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)
		var contacts atomic.Int64
		go func() {
			for {
				connection, err := listener.Accept()
				if err != nil {
					return
				}
				contacts.Add(1)
				_ = connection.Close()
			}
		}()
		t.Cleanup(func() { _ = listener.Close() })
		address := "http://" + listener.Addr().String()

		client := http.Client{Timeout: 5 * time.Second}
		_, probeErr := client.Get(address)
		require.Error(t, probeErr)
		require.EqualValues(t, 1, contacts.Load(), "the listener sees a contact")
		contacts.Store(0)

		repo := projectsPromiseRepo(t)
		projects := repo.run(t, nil, "projects", "--server="+address, "--token=gav_not_used")
		config := repo.run(t, []string{"GAVEL_SERVER_URL=" + address}, "config")

		assert.Equal(t, 0, projects.ExitCode, projects.Stderr)
		assert.Equal(t, 0, config.ExitCode, config.Stderr)
		assert.Equal(t, address, projectsPromiseDocumentOf(t, projects).Server)
		assert.Equal(t, address, configPromiseDocumentOf(t, config).Server)
		assert.EqualValues(t, 0, contacts.Load())
	})

	t.Run("projects-19 the server it names is --server before server.url", func(t *testing.T) {
		repo := projectsPromiseRepo(t)

		fromFile, _ := projectsPromiseListed(t, repo, nil)
		fromFlag, _ := projectsPromiseListed(t, repo, []string{"GAVEL_SERVER_URL=http://from-the-variable.example"}, "--server=http://from-the-flag.example")

		assert.Equal(t, "http://from-the-file.example", fromFile.Server)
		assert.Equal(t, "http://from-the-flag.example", fromFlag.Server)
	})

	t.Run("projects-20 a server address without http or https is refused", func(t *testing.T) {
		repo := projectsPromiseRepo(t)
		require.Equal(t, 0, repo.run(t, nil, "projects", "--server=https://good.example").ExitCode)

		for _, address := range []string{"localhost:8080", "ftp://host.example", "host.example"} {
			result := repo.run(t, nil, "projects", "--server="+address)
			assert.Equal(t, 1, result.ExitCode, address)
			assert.Empty(t, result.Stdout, address)
			assert.Contains(t, result.Stderr, "must start with http:// or https://", address)
		}
	})

	t.Run("projects-21 with --config it reads the file that you name, from a subfolder", func(t *testing.T) {
		repo := projectsPromiseRepo(t)
		repo.write(t, "other/gavel.yaml", strings.Replace(projectsPromiseGavelYAML, "name: two", "name: elsewhere", 1))
		repo.write(t, "sub/.keep", "")

		result := runConfigPromiseGavel(t, filepath.Join(repo.dir, "sub"), repo.dir, nil, "projects", "--config", "../other/gavel.yaml")

		require.Equal(t, 0, result.ExitCode, result.Stderr)
		assert.Equal(t, []string{"One App", "elsewhere", "three"}, projectsPromiseNames(projectsPromiseDocumentOf(t, result)))
		own := repo.run(t, nil, "projects")
		assert.Equal(t, []string{"One App", "two", "three"}, projectsPromiseNames(projectsPromiseDocumentOf(t, own)))
	})

	t.Run("projects-22 an empty --config is refused by projects and by config", func(t *testing.T) {
		repo := projectsPromiseRepo(t)

		for _, command := range []string{"projects", "config"} {
			result := repo.run(t, nil, command, "--config", "")
			assert.Equal(t, 1, result.ExitCode, command)
			assert.Empty(t, result.Stdout, command)
			assert.Contains(t, result.Stderr, "the config path was given empty", command)
		}
	})

	t.Run("projects-23 the same bridge name with two different aspects in two projects is refused", func(t *testing.T) {
		bridges := func(aspect string) string {
			return "    bridges:\n      - name: shellcheck\n        aspect: " + aspect + "\n        sarif_suffix: .shellcheck.sarif\n"
		}
		build := func(first, second string) string {
			return `name: demo
projects:
  - name: a
    pattern: //a/...
    tooling:
      go: [golangci-lint]
` + bridges(first) + `  - name: b
    pattern: //b/...
    tooling:
      go: [golangci-lint]
` + bridges(second)
		}
		same := newConfigPromiseRepo(t, build("//tools:lint.bzl%shellcheck", "//tools:lint.bzl%shellcheck"))
		assert.Equal(t, 0, same.run(t, nil, "projects").ExitCode)

		different := newConfigPromiseRepo(t, build("//tools:lint.bzl%shellcheck", "//tools:other.bzl%shellcheck"))
		result := different.run(t, nil, "projects")

		assert.Equal(t, 1, result.ExitCode)
		assert.Empty(t, result.Stdout)
		assert.Contains(t, result.Stderr, `"shellcheck"`)
	})
}

func projectsPromiseNames(document projectsPromiseDocument) []string {
	var names []string
	for _, project := range document.Projects {
		names = append(names, project.Name)
	}
	return names
}
