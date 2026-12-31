//go:build e2e

package e2e_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func jwsRepositoryOfTheScene(t *testing.T, sc *jwsScene) {
	t.Helper()
	jwsGit(t, sc.workspace, "init", "-b", "main")
	t.Cleanup(func() { require.NoError(t, os.RemoveAll(filepath.Join(sc.workspace, ".git"))) })
	require.NoError(t, os.WriteFile(filepath.Join(sc.workspace, ".git", "info", "exclude"), []byte("bazel-*\n"), 0o644))
	jwsGit(t, sc.workspace, "add", "-A")
	jwsGit(t, sc.workspace, "commit", "-m", "base")
}

func (sc *jwsScene) commitEverything(t *testing.T) string {
	t.Helper()
	jwsGit(t, sc.workspace, "add", "-A")
	jwsGit(t, sc.workspace, "commit", "-m", "work")
	return jwsGit(t, sc.workspace, "rev-parse", "HEAD")
}

func (sc *jwsScene) pleadingNumbersOf(t *testing.T, project string) []int {
	t.Helper()
	var page struct {
		Items []struct {
			ProjectKey string `json:"project_key"`
			Number     int    `json:"number"`
		} `json:"items"`
	}
	require.NoError(t, json.Unmarshal(sc.admin.expect(t, http.StatusOK, get("/pleadings?limit=100")), &page))
	numbers := []int{}
	for _, item := range page.Items {
		if item.ProjectKey == project {
			numbers = append(numbers, item.Number)
		}
	}
	return numbers
}

func TestServer_JudgeWithServerUncommittedChanges(t *testing.T) {
	sc := jwsStartScene(t)

	t.Run("a tracked change is judged here and the server gets no run, and the same tree committed is sent", func(t *testing.T) {
		sc.declareProjects(t, "jwu-1")
		sc.seed(t, "jwu-1")
		sc.putGate(t, "jwu-1", jwsCountGate(0, 0))
		jwsRepositoryOfTheScene(t, sc)
		head := jwsGit(t, sc.workspace, "rev-parse", "HEAD")
		runsBefore := len(sc.runsOf(t, "jwu-1"))
		baselineBefore := sc.baselineOf(t, "jwu-1")
		verdictBefore := sc.projectOnServer(t, "jwu-1")["latest_verdict"]
		sc.appendToProduct(t, jwsErrorFunction("Orphan"))

		here := sc.judge(t, sc.invocation("jwu-1", head))

		assert.Equal(t, 1, here.exit, here.stderr)
		assert.Equal(t, "fail", here.said.Verdict, "judged with the gate of the server")
		assert.Equal(t, "local", here.said.JudgedBy)
		assert.Equal(t, "server", here.said.GateFrom)
		assert.Equal(t, 2, here.said.Newness.NewFindings, "compared with the baseline of the server")
		assert.Contains(t, here.said.noteCodes(), "uncommitted_changes")
		assert.Len(t, sc.runsOf(t, "jwu-1"), runsBefore, "the server has no new run")
		assert.Equal(t, baselineBefore, sc.baselineOf(t, "jwu-1"))
		assert.JSONEq(t, string(verdictBefore), string(sc.projectOnServer(t, "jwu-1")["latest_verdict"]))

		committed := sc.commitEverything(t)
		sent := sc.judge(t, sc.invocation("jwu-1", committed))

		assert.Equal(t, 1, sent.exit, sent.stderr)
		assert.Equal(t, "server", sent.said.JudgedBy)
		assert.NotContains(t, sent.said.noteCodes(), "uncommitted_changes", "the control: the same tree, committed")
		assert.Equal(t, committed, sc.runFor(t, "jwu-1", committed).CommitSHA)
		assert.Len(t, sc.runsOf(t, "jwu-1"), runsBefore+1)
	})

	t.Run("a change that is only staged is a change too", func(t *testing.T) {
		sc.declareProjects(t, "jwu-2")
		sc.seed(t, "jwu-2")
		jwsRepositoryOfTheScene(t, sc)
		head := jwsGit(t, sc.workspace, "rev-parse", "HEAD")
		runsBefore := len(sc.runsOf(t, "jwu-2"))
		sc.appendToProduct(t, jwsWarningFunction("Staged"))
		jwsGit(t, sc.workspace, "add", sc.product)

		staged := sc.judge(t, sc.invocation("jwu-2", head))

		assert.Equal(t, "local", staged.said.JudgedBy)
		assert.Len(t, sc.runsOf(t, "jwu-2"), runsBefore)
	})

	t.Run("a pull request of a run with changes is not filed and the note says why", func(t *testing.T) {
		sc.declareProjects(t, "jwu-3")
		sc.seed(t, "jwu-3")
		jwsRepositoryOfTheScene(t, sc)
		head := jwsGit(t, sc.workspace, "rev-parse", "HEAD")
		sc.appendToProduct(t, jwsWarningFunction("Late"))
		dirty := sc.invocation("jwu-3", head)
		dirty.branch = "feature"
		dirty.extra = []string{"--pr-number=9", "--pr-title=late"}

		here := sc.judge(t, dirty)

		assert.Equal(t, 0, here.exit, here.stderr)
		assert.Equal(t, "local", here.said.JudgedBy)
		var why string
		for _, note := range here.said.Notes {
			if note.Code == "pull_request_not_filed" {
				why = note.Text
			}
		}
		assert.Contains(t, why, "not committed")
		assert.NotContains(t, why, "does not update the baseline")
		assert.Empty(t, sc.pleadingNumbersOf(t, "jwu-3"))

		committed := sc.commitEverything(t)
		clean := sc.invocation("jwu-3", committed)
		clean.branch = "feature"
		clean.extra = dirty.extra
		sent := sc.judge(t, clean)

		assert.Equal(t, 0, sent.exit, sent.stderr)
		assert.NotContains(t, sent.said.noteCodes(), "pull_request_not_filed")
		assert.Equal(t, []int{9}, sc.pleadingNumbersOf(t, "jwu-3"), "the control: committed, the pull request is filed")
	})

	t.Run("an untracked file that no target reads and a file of the results do not stop the run from being sent", func(t *testing.T) {
		sc.declareProjects(t, "jwu-4")
		sc.seed(t, "jwu-4")
		jwsRepositoryOfTheScene(t, sc)
		head := jwsGit(t, sc.workspace, "rev-parse", "HEAD")
		runsBefore := len(sc.runsOf(t, "jwu-4"))
		require.NoError(t, os.WriteFile(filepath.Join(sc.workspace, "out.sarif"), []byte("{}\n"), 0o644))

		sent := sc.judge(t, sc.invocation("jwu-4", head))

		assert.Equal(t, 0, sent.exit, sent.stderr)
		assert.Equal(t, "server", sent.said.JudgedBy)
		assert.Len(t, sc.runsOf(t, "jwu-4"), runsBefore+1)
		again := sc.judge(t, sc.invocation("jwu-4", head))
		assert.Equal(t, "server", again.said.JudgedBy, "what the first run wrote under .gavel is not a change")
	})
}
