//go:build e2e

package e2e_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type corpusPleading struct {
	number int
	title  string
	author string
	commit string
	branch string
}

type corpusStoredPleading struct {
	ID         string  `json:"id"`
	ProjectKey string  `json:"project_key"`
	Number     int     `json:"number"`
	Title      string  `json:"title"`
	Petitioner string  `json:"petitioner"`
	CommitSHA  string  `json:"commit_sha"`
	CaseFileID *string `json:"case_file_id"`
	GateResult *struct {
		Passed       bool `json:"passed"`
		JudgedByGate bool `json:"judged_by_gate"`
	} `json:"gate_result"`
}

func pullRequestOf(number int, commit, branch string) corpusPleading {
	return corpusPleading{number: number, title: fmt.Sprintf("Pull request %d", number), author: "ana", commit: commit, branch: branch}
}

func (c corpusCaller) file(t *testing.T, projectKey string, p corpusPleading) (int, string, []byte) {
	t.Helper()
	body := fmt.Sprintf(`{"number":%d,"title":%q,"petitioner":%q,"source_branch":%q,"target_branch":"main","commit_sha":%q,"run_branch":%q}`,
		p.number, p.title, p.author, p.branch, p.commit, p.branch)
	status, answer := c.send(t, http.MethodPost, "/projects/"+projectKey+"/pleadings", body)
	var filed struct {
		ID string `json:"pleading_id"`
	}
	if status == http.StatusOK || status == http.StatusCreated {
		require.NoError(t, json.Unmarshal(answer, &filed))
	}
	return status, filed.ID, answer
}

func (c corpusCaller) filed(t *testing.T, projectKey string, p corpusPleading) string {
	t.Helper()
	status, id, answer := c.file(t, projectKey, p)
	require.Contains(t, []int{http.StatusOK, http.StatusCreated}, status, string(answer))
	return id
}

func (c corpusCaller) pleading(t *testing.T, id string) corpusStoredPleading {
	t.Helper()
	var stored corpusStoredPleading
	c.read(t, "/pleadings/"+id, &stored)
	return stored
}

func (c corpusCaller) pleadings(t *testing.T, query string) []corpusStoredPleading {
	t.Helper()
	var page struct {
		Items []corpusStoredPleading `json:"items"`
	}
	c.read(t, "/pleadings?limit=200&"+query, &page)
	return page.Items
}

func pleadingNumbers(items []corpusStoredPleading) []int {
	numbers := make([]int, 0, len(items))
	for _, item := range items {
		numbers = append(numbers, item.Number)
	}
	return numbers
}

func passingRun(commit, branch string, ago time.Duration) corpusRun {
	return corpusRun{commit: commit, branch: branch, startedAt: corpusMoment(ago), findings: []corpusFinding{}}
}

func failingRun(commit, branch string, ago time.Duration) corpusRun {
	return corpusRun{commit: commit, branch: branch, startedAt: corpusMoment(ago), findings: []corpusFinding{newCorpusFinding("failing-" + commit)}}
}

func TestServer_PullRequestsPromises(t *testing.T) {
	scene := startCorpusScene(t, "pull_requests_promises")
	boss := scene.boss

	t.Run("pull-requests-06", func(t *testing.T) {
		project := boss.createProject(t, "p06", true)
		failingFirst := boss.record(t, project.ID, failingRun("p06-c1", "feat/6", 300*time.Second))
		id := boss.filed(t, "p06", pullRequestOf(6, "p06-c1", "feat/6"))
		require.Equal(t, "p06-c1", boss.pleading(t, id).CommitSHA)
		require.False(t, boss.pleading(t, id).GateResult.Passed)
		require.Equal(t, failingFirst, *boss.pleading(t, id).CaseFileID)

		passing := boss.record(t, project.ID, passingRun("p06-c2", "feat/6", 200*time.Second))
		boss.filed(t, "p06", pullRequestOf(6, "p06-c2", "feat/6"))
		require.Equal(t, "p06-c2", boss.pleading(t, id).CommitSHA)
		require.True(t, boss.pleading(t, id).GateResult.Passed)

		boss.record(t, project.ID, failingRun("p06-c1", "feat/6", 100*time.Second))
		boss.filed(t, "p06", pullRequestOf(6, "p06-c1", "feat/6"))

		after := boss.pleading(t, id)
		assert.Equal(t, "p06-c2", after.CommitSHA)
		assert.True(t, after.GateResult.Passed)
		assert.Equal(t, passing, *after.CaseFileID)
		assert.Len(t, boss.pleadings(t, "project_id="+project.ID), 1)
	})

	t.Run("pull-requests-07", func(t *testing.T) {
		project := boss.createProject(t, "p07", true)
		startedFirst := boss.record(t, project.ID, corpusRun{commit: "p07-c", branch: "feat/7", startedAt: corpusMoment(200 * time.Second), findings: []corpusFinding{newCorpusFinding("p07-bad")}, open: true})
		startedLast := boss.record(t, project.ID, corpusRun{commit: "p07-c", branch: "feat/7", startedAt: corpusMoment(100 * time.Second), findings: []corpusFinding{}, open: true})

		require.Equal(t, "pass", boss.finalize(t, startedLast))
		id := boss.filed(t, "p07", pullRequestOf(7, "p07-c", "feat/7"))
		require.Equal(t, startedLast, *boss.pleading(t, id).CaseFileID)

		require.Equal(t, "fail", boss.finalize(t, startedFirst))
		boss.filed(t, "p07", pullRequestOf(7, "p07-c", "feat/7"))

		after := boss.pleading(t, id)
		assert.True(t, after.GateResult.Passed)
		assert.Equal(t, startedLast, *after.CaseFileID)
	})

	t.Run("pull-requests-08", func(t *testing.T) {
		project := boss.createProject(t, "p08", true)
		judged := boss.record(t, project.ID, passingRun("p08-c", "feat/8", 200*time.Second))
		id := boss.filed(t, "p08", pullRequestOf(8, "p08-c", "feat/8"))
		require.True(t, boss.pleading(t, id).GateResult.Passed)

		absolute := failingRun("p08-c", "feat/8", 100*time.Second)
		absolute.absolute = true
		absoluteRun := boss.record(t, project.ID, absolute)
		require.Equal(t, "fail", boss.outcomeOf(t, absoluteRun))
		boss.filed(t, "p08", pullRequestOf(8, "p08-c", "feat/8"))

		after := boss.pleading(t, id)
		assert.True(t, after.GateResult.Passed)
		assert.Equal(t, judged, *after.CaseFileID)
	})

	t.Run("pull-requests-10", func(t *testing.T) {
		project := boss.createProject(t, "p10", true)
		boss.record(t, project.ID, passingRun("p10-c", "feat/10", 100*time.Second))
		viewer := scene.person(t, "viewer")
		viewerToken := scene.mint(t, viewer, "read")
		maintainer := scene.person(t, "maintainer")
		require.Empty(t, boss.pleadings(t, "project_id="+project.ID))

		for name, caller := range map[string]corpusCaller{"session": viewer, "token": viewerToken} {
			status, _, answer := caller.file(t, "p10", pullRequestOf(10, "p10-c", "feat/10"))
			assert.Equal(t, http.StatusForbidden, status, "%s: %s", name, answer)
		}
		assert.Empty(t, boss.pleadings(t, "project_id="+project.ID))

		status, _, answer := maintainer.file(t, "p10", pullRequestOf(10, "p10-c", "feat/10"))
		assert.Equal(t, http.StatusCreated, status, string(answer))
		assert.Equal(t, []int{10}, pleadingNumbers(boss.pleadings(t, "project_id="+project.ID)))
	})

	t.Run("pull-requests-11", func(t *testing.T) {
		project := boss.createProject(t, "p11", true)
		boss.record(t, project.ID, passingRun("p11-c", "feat/11", 100*time.Second))
		require.Empty(t, boss.pleadings(t, "project_id="+project.ID))

		for _, scope := range []string{"read", "project_sync"} {
			status, _, answer := scene.mint(t, boss, scope).file(t, "p11", pullRequestOf(11, "p11-c", "feat/11"))
			assert.Equal(t, http.StatusForbidden, status, "%s: %s", scope, answer)
		}
		assert.Empty(t, boss.pleadings(t, "project_id="+project.ID))

		status, _, answer := scene.mint(t, boss, "ingest").file(t, "p11", pullRequestOf(11, "p11-c", "feat/11"))
		assert.Equal(t, http.StatusCreated, status, string(answer))
		assert.Equal(t, []int{11}, pleadingNumbers(boss.pleadings(t, "project_id="+project.ID)))
	})

	t.Run("pull-requests-12", func(t *testing.T) {
		project := boss.createProject(t, "p12", true)
		boss.record(t, project.ID, passingRun("p12-judged", "feat/12", 100*time.Second))
		boss.record(t, project.ID, corpusRun{commit: "p12-open", branch: "feat/12-open", findings: []corpusFinding{}, open: true})

		refused := map[string]corpusPleading{
			"a commit nobody judged":     pullRequestOf(1, "p12-nobody", "feat/12"),
			"the branch of another run":  pullRequestOf(2, "p12-judged", "feat/12-other"),
			"a run still receiving data": pullRequestOf(3, "p12-open", "feat/12-open"),
		}
		for name, pleading := range refused {
			status, _, answer := boss.file(t, "p12", pleading)
			assert.Equal(t, http.StatusConflict, status, "%s: %s", name, answer)
		}
		assert.Empty(t, boss.pleadings(t, "project_id="+project.ID))

		status, _, answer := boss.file(t, "p12", pullRequestOf(4, "p12-judged", "feat/12"))
		assert.Equal(t, http.StatusCreated, status, string(answer))
		assert.Equal(t, []int{4}, pleadingNumbers(boss.pleadings(t, "project_id="+project.ID)))
	})

	t.Run("pull-requests-13", func(t *testing.T) {
		project := boss.createProject(t, "p13", true)
		boss.record(t, project.ID, passingRun("p13-c", "feat/13", 100*time.Second))

		for number := 100; number < 115; number++ {
			var wg sync.WaitGroup
			ids := make([]string, 4)
			statuses := make([]int, 4)
			for i := range ids {
				wg.Add(1)
				go func() {
					defer wg.Done()
					status, id, _ := boss.file(t, "p13", pullRequestOf(number, "p13-c", "feat/13"))
					statuses[i], ids[i] = status, id
				}()
			}
			wg.Wait()

			var same []corpusStoredPleading
			for _, item := range boss.pleadings(t, "project_id="+project.ID) {
				if item.Number == number {
					same = append(same, item)
				}
			}
			require.Len(t, same, 1, "number %d", number)
			for i := range ids {
				assert.Contains(t, []int{http.StatusOK, http.StatusCreated}, statuses[i], "number %d", number)
				assert.Equal(t, same[0].ID, ids[i], "number %d", number)
			}
		}
	})

	t.Run("pull-requests-16", func(t *testing.T) {
		project := boss.createProject(t, "p16", true)
		boss.record(t, project.ID, passingRun("p16-c", "feat/16", 100*time.Second))
		first := pullRequestOf(7, "p16-c", "feat/16")
		first.title = "First title"
		second := first
		second.title = "Second title"

		createdStatus, createdID, _ := boss.file(t, "p16", first)
		require.Equal(t, http.StatusCreated, createdStatus)
		amendedStatus, amendedID, _ := boss.file(t, "p16", second)

		assert.Equal(t, http.StatusOK, amendedStatus)
		assert.Equal(t, createdID, amendedID)
		listed := boss.pleadings(t, "project_id="+project.ID)
		require.Len(t, listed, 1)
		assert.Equal(t, "Second title", listed[0].Title)
	})

	t.Run("pull-requests-17", func(t *testing.T) {
		a := boss.createProject(t, "p17-a", true)
		b := boss.createProject(t, "p17-b", true)
		boss.gavelspace(t, "p17-space", a, b)
		boss.record(t, a.ID, passingRun("p17-ca", "feat/17", 100*time.Second))
		boss.record(t, b.ID, passingRun("p17-cb", "feat/17", 100*time.Second))

		idA := boss.filed(t, "p17-a", pullRequestOf(7, "p17-ca", "feat/17"))
		idB := boss.filed(t, "p17-b", pullRequestOf(7, "p17-cb", "feat/17"))

		assert.NotEqual(t, idA, idB)
		projects := map[string]int{}
		for _, item := range boss.pleadings(t, "gavelspace=p17-space") {
			projects[item.ProjectKey] = item.Number
		}
		assert.Equal(t, map[string]int{"p17-a": 7, "p17-b": 7}, projects)
	})

	t.Run("pull-requests-19", func(t *testing.T) {
		project := boss.createProject(t, "p19", true)
		boss.record(t, project.ID, passingRun("p19-c", "feat/19", 100*time.Second))
		withAuthor := pullRequestOf(19, "p19-c", "feat/19")
		withAuthor.author = "ana"
		id := boss.filed(t, "p19", withAuthor)
		require.Equal(t, "ana", boss.pleading(t, id).Petitioner)

		withoutAuthor := withAuthor
		withoutAuthor.author = ""
		boss.filed(t, "p19", withoutAuthor)
		assert.Equal(t, "ana", boss.pleading(t, id).Petitioner)

		another := withAuthor
		another.author = "bob"
		boss.filed(t, "p19", another)
		assert.Equal(t, "bob", boss.pleading(t, id).Petitioner)
	})

	t.Run("pull-requests-21", func(t *testing.T) {
		project := boss.createProject(t, "p21", true)
		boss.record(t, project.ID, passingRun("p21-c1", "feat/21", 300*time.Second))
		boss.record(t, project.ID, passingRun("p21-c2", "feat/21", 200*time.Second))
		boss.filed(t, "p21", pullRequestOf(1, "p21-c1", "feat/21"))
		boss.filed(t, "p21", pullRequestOf(2, "p21-c1", "feat/21"))
		require.Equal(t, []int{2, 1}, pleadingNumbers(boss.pleadings(t, "project_id="+project.ID)))

		boss.filed(t, "p21", pullRequestOf(1, "p21-c2", "feat/21"))

		assert.Equal(t, []int{1, 2}, pleadingNumbers(boss.pleadings(t, "project_id="+project.ID)))
	})

	t.Run("pull-requests-26", func(t *testing.T) {
		project := boss.createProject(t, "p26", true)
		boss.record(t, project.ID, passingRun("p26-c", "feat/26", 100*time.Second))
		boss.filed(t, "p26", pullRequestOf(1, "p26-c", "feat/26"))
		boss.gavelspace(t, "p26-space", project)
		require.Equal(t, []int{1}, pleadingNumbers(boss.pleadings(t, "project_id="+project.ID)))
		require.Equal(t, []int{1}, pleadingNumbers(boss.pleadings(t, "gavelspace=p26-space")))

		assert.Equal(t, http.StatusNotFound, boss.status(t, "/pleadings?project_id="+corpusUnknownID))
		assert.Equal(t, http.StatusNotFound, boss.status(t, "/pleadings?gavelspace=p26-no-such-space"))
		assert.Equal(t, http.StatusNotFound, boss.status(t, "/projects/p26-no-such-project/pleadings"))
	})
}
