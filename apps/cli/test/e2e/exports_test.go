//go:build e2e

package e2e_test

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type exportedSarif struct {
	Version string `json:"version"`
	Runs    []struct {
		Tool struct {
			Driver struct {
				Name string `json:"name"`
			} `json:"driver"`
		} `json:"tool"`
		Results []struct {
			Locations []struct {
				PhysicalLocation struct {
					ArtifactLocation struct {
						URI string `json:"uri"`
					} `json:"artifactLocation"`
				} `json:"physicalLocation"`
			} `json:"locations"`
		} `json:"results"`
	} `json:"runs"`
}

type judgedForExport struct {
	FindingsCount   int      `json:"findings_count"`
	CoveragePercent *float64 `json:"coverage_percent"`
	ReportedTools   []string `json:"reported_tools"`
	CoverageByFile  []struct {
		FilePath     string `json:"file_path"`
		CoveredLines int    `json:"covered_lines"`
		TotalLines   int    `json:"total_lines"`
	} `json:"coverage_by_file"`
}

func exportedBy(t *testing.T, workspace, config, project string) (judgedForExport, exportedSarif, string) {
	t.Helper()
	out := t.TempDir()
	sarifPath, lcovPath := filepath.Join(out, "report.sarif"), filepath.Join(out, "coverage.lcov")
	result := runGavelInDir(t, workspace, "judge", "--config="+config, "--project="+project, "--commit=e1", "--branch=main",
		"--no-baseline-update", "--json", "--output-sarif="+sarifPath, "--output-lcov="+lcovPath)
	require.Equal(t, 0, result.ExitCode, "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
	var parsed struct {
		Projects []judgedForExport `json:"projects"`
	}
	require.NoError(t, json.Unmarshal([]byte(result.Stdout), &parsed), result.Stdout)
	require.Len(t, parsed.Projects, 1)

	var sarif exportedSarif
	require.NoError(t, json.Unmarshal(mustRead(t, sarifPath), &sarif))
	lcov := ""
	if data, err := os.ReadFile(lcovPath); err == nil {
		lcov = string(data)
	}
	return parsed.Projects[0], sarif, lcov
}

func toolsOf(sarif exportedSarif) []string {
	names := make([]string, 0, len(sarif.Runs))
	for _, run := range sarif.Runs {
		names = append(names, run.Tool.Driver.Name)
	}
	sort.Strings(names)
	return names
}

func exportsDeclaration() string {
	return declaration(
		projectGate("clean", "//clean/...", "go: [golangci-lint, archtest]"),
		projectGate("noisy", "//internal/domain/product/...", "go: [golangci-lint, archtest]"),
	)
}

func TestJudge_TheSarifHasARunForEachToolThatLookedAlsoWhenItFoundNothing(t *testing.T) {
	workspace := usableWorkspace(t)
	config := declared(t, "exports", exportsDeclaration())

	clean, cleanSarif, _ := exportedBy(t, workspace, config, "clean")

	assert.Equal(t, "2.1.0", cleanSarif.Version)
	assert.Equal(t, []string{"golangci-lint"}, clean.ReportedTools)
	assert.Equal(t, clean.ReportedTools, toolsOf(cleanSarif), "a tool that looked and found nothing has its run, with no result")
	require.Len(t, cleanSarif.Runs, 1)
	assert.Empty(t, cleanSarif.Runs[0].Results)
	assert.Zero(t, clean.FindingsCount)
}

func TestJudge_TheSarifGivesTheFindingsWithPathsOfTheWorkspace(t *testing.T) {
	workspace := usableWorkspace(t)
	config := declared(t, "exports", exportsDeclaration())

	noisy, sarif, _ := exportedBy(t, workspace, config, "noisy")

	assert.Equal(t, noisy.ReportedTools, toolsOf(sarif))
	var results int
	for _, run := range sarif.Runs {
		for _, result := range run.Results {
			results++
			require.NotEmpty(t, result.Locations)
			uri := result.Locations[0].PhysicalLocation.ArtifactLocation.URI
			assert.False(t, filepath.IsAbs(uri), "%s is a path of the workspace, not of the machine", uri)
			assert.NotContains(t, uri, "bazel-out")
			assert.NotContains(t, uri, "external/")
			_, err := os.Stat(filepath.Join(workspace, filepath.FromSlash(uri)))
			assert.NoError(t, err, "%s is a file of the workspace", uri)
		}
	}
	assert.Equal(t, noisy.FindingsCount, results, "the SARIF holds the findings that the JSON counts")
	assert.Positive(t, results)
}

func TestJudge_TheLcovHasTheFiguresOfTheJSON(t *testing.T) {
	workspace := usableWorkspace(t)
	config := declared(t, "exports", exportsDeclaration())

	clean, _, lcov := exportedBy(t, workspace, config, "clean")

	require.NotEmpty(t, lcov, "a project whose coverage was measured has an LCOV report")
	require.NotNil(t, clean.CoveragePercent)
	require.NotEmpty(t, clean.CoverageByFile)
	type lines struct{ found, hit int }
	byFile := map[string]lines{}
	current := ""
	scanner := bufio.NewScanner(strings.NewReader(lcov))
	var found, hit int
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case strings.HasPrefix(line, "SF:"):
			current = strings.TrimPrefix(line, "SF:")
		case strings.HasPrefix(line, "LF:"):
			found, _ = strconv.Atoi(strings.TrimPrefix(line, "LF:"))
		case strings.HasPrefix(line, "LH:"):
			hit, _ = strconv.Atoi(strings.TrimPrefix(line, "LH:"))
		case line == "end_of_record":
			byFile[current] = lines{found: found, hit: hit}
		}
	}
	require.NoError(t, scanner.Err())
	var totalFound, totalHit int
	for _, file := range clean.CoverageByFile {
		assert.Equal(t, lines{found: file.TotalLines, hit: file.CoveredLines}, byFile[file.FilePath], file.FilePath)
		totalFound += file.TotalLines
		totalHit += file.CoveredLines
	}
	assert.Len(t, byFile, len(clean.CoverageByFile), "the LCOV holds the files of the JSON and no other")
	assert.InDelta(t, *clean.CoveragePercent, 100*float64(totalHit)/float64(totalFound), 0.001)
}
