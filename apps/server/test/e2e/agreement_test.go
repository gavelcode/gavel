//go:build e2e

package e2e_test

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func copiedExample(t *testing.T) string {
	t.Helper()
	source := filepath.Join(projectRoot(t), "examples", "go-repo")
	target := t.TempDir()
	err := filepath.WalkDir(source, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		if relative == "." {
			return nil
		}
		if strings.HasPrefix(entry.Name(), "bazel-") || relative == filepath.Join(".gavel", "baseline") {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		destination := filepath.Join(target, relative)
		if entry.IsDir() {
			return os.MkdirAll(destination, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(destination, data, 0o644)
	})
	require.NoError(t, err)
	return target
}

func replaceInFile(t *testing.T, path, old, replacement string) {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Contains(t, string(data), old)
	require.NoError(t, os.WriteFile(path, []byte(strings.Replace(string(data), old, replacement, 1)), 0o644))
}

func appendToFile(t *testing.T, path, text string) {
	t.Helper()
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	require.NoError(t, err)
	_, err = file.WriteString(text)
	require.NoError(t, err)
	require.NoError(t, file.Close())
}

type whatAJudgmentSays struct {
	Verdict         string   `json:"verdict"`
	JudgedBy        string   `json:"judged_by"`
	FindingsCount   int      `json:"findings_count"`
	ViolationsCount int      `json:"violations_count"`
	CoveragePercent *float64 `json:"coverage_percent"`
	Rulings         []struct {
		Subtype string `json:"subtype"`
		State   string `json:"state"`
		Passed  bool   `json:"passed"`
		Detail  string `json:"detail"`
	} `json:"rulings"`
	Notes []struct {
		Code string `json:"code"`
		Text string `json:"text"`
	} `json:"notes"`
	NobodyLooked       bool     `json:"nobody_looked"`
	AnalysisIncomplete bool     `json:"analysis_incomplete"`
	CoverageIncomplete bool     `json:"coverage_incomplete"`
	ReportedTools      []string `json:"reported_tools"`
	Delta              *struct {
		BaselineHasCoverageByFile bool `json:"baseline_has_coverage_by_file"`
	} `json:"delta"`
	Newness struct {
		FindingsComparison string `json:"findings_comparison"`
		NewFindings        int    `json:"new_findings"`
		AcceptedFindings   int    `json:"accepted_findings"`
		ViolationsCompared string `json:"violations_comparison"`
		NewViolations      int    `json:"new_violations"`
		AcceptedViolations int    `json:"accepted_violations"`
	} `json:"newness"`
}

func judgedInWorkspace(t *testing.T, workspace, commit string, extra ...string) whatAJudgmentSays {
	t.Helper()
	args := append([]string{"judge", "--project=api-gateway", "--json", "--branch=main", "--commit=" + commit}, extra...)
	stdout, stderr, exitCode := runGavel(t, workspace, args...)
	require.True(t, exitCode == 0 || exitCode == 1, "judge should produce a verdict; stdout: %s\nstderr: %s", stdout, stderr)
	var parsed struct {
		Projects []whatAJudgmentSays `json:"projects"`
	}
	require.NoError(t, json.Unmarshal([]byte(stdout), &parsed), "stdout: %s", stdout)
	require.Len(t, parsed.Projects, 1)
	return parsed.Projects[0]
}

func TestServer_TheSameWorkspaceIsJudgedTheSameWithoutAServerAndWithOne(t *testing.T) {
	srv := startRealServer(t)
	token := issueToken(t, srv.URL)
	workspace := copiedExample(t)
	declaration := filepath.Join(workspace, ".gavel", "gavel.yaml")
	replaceInFile(t, declaration, "min: 90", "min: 0")
	withServer := []string{"--server=" + srv.URL, "--token=" + token}

	seedLocal := judgedInWorkspace(t, workspace, "seed")
	seedServer := judgedInWorkspace(t, workspace, "seed", withServer...)
	require.Equal(t, "fail", seedLocal.Verdict, "the first run has findings that nobody accepted yet")
	require.Equal(t, seedLocal.Verdict, seedServer.Verdict)

	product := filepath.Join(workspace, "internal", "domain", "product", "product.go")
	original, err := os.ReadFile(product)
	require.NoError(t, err)
	restore := func() { require.NoError(t, os.WriteFile(product, original, 0o644)) }

	scenarios := []struct {
		name    string
		prepare func()
		check   func(t *testing.T, said whatAJudgmentSays)
	}{
		{
			name:    "a run that passes",
			prepare: func() {},
			check: func(t *testing.T, said whatAJudgmentSays) {
				assert.Equal(t, "pass", said.Verdict)
				assert.Zero(t, said.Newness.NewFindings)
				assert.Positive(t, said.Newness.AcceptedFindings)
			},
		},
		{
			name: "a run that fails for a new finding",
			prepare: func() {
				appendToFile(t, product, "\nfunc Discarded() {\n\tNewProduct(1, \"n\", \"d\", order.Money{})\n}\n")
			},
			check: func(t *testing.T, said whatAJudgmentSays) {
				assert.Equal(t, "fail", said.Verdict)
				assert.Positive(t, said.Newness.NewFindings)
				assert.False(t, said.AnalysisIncomplete)
			},
		},
		{
			name: "a run where a tool fails",
			prepare: func() {
				appendToFile(t, product, "\nfunc broken( {\n")
			},
			check: func(t *testing.T, said whatAJudgmentSays) {
				assert.Equal(t, "fail", said.Verdict)
				assert.True(t, said.AnalysisIncomplete, "a build that fails is not a clean analysis")
				var codes []string
				for _, note := range said.Notes {
					codes = append(codes, note.Code)
				}
				assert.Contains(t, codes, "tool_failed")
			},
		},
		{
			name: "a run where nobody looks",
			prepare: func() {
				replaceInFile(t, declaration, "go: [golangci-lint, archtest]", "go: [archtest]")
			},
			check: func(t *testing.T, said whatAJudgmentSays) {
				assert.Equal(t, "fail", said.Verdict)
				assert.True(t, said.NobodyLooked)
			},
		},
	}
	for index, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			restore()
			scenario.prepare()
			commit := "scenario" + string(rune('a'+index))

			local := judgedInWorkspace(t, workspace, commit, "--no-baseline-update")
			sent := judgedInWorkspace(t, workspace, commit, withServer...)

			assert.Equal(t, "local", local.JudgedBy)
			assert.Equal(t, "server", sent.JudgedBy)
			scenario.check(t, local)
			local.JudgedBy, sent.JudgedBy = "", ""
			assert.Equal(t, local, sent, "the same workspace says the same with and without a server")
		})
	}
}
