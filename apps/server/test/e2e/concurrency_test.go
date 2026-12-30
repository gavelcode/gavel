//go:build e2e

package e2e_test

import (
	"fmt"
	"net/http"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func startedAt(second int) string {
	return fmt.Sprintf("2020-01-01T00:00:%02d.000Z", second)
}

type runListed struct {
	CommitSHA     string `json:"commit_sha"`
	Verdict       string `json:"verdict_outcome"`
	TotalFindings *int   `json:"total_findings"`
}

func runsOfProject(t *testing.T, serverURL, readToken, projectID string) []runListed {
	t.Helper()
	var runs []runListed
	cursor := ""
	for {
		var page struct {
			Items      []runListed `json:"items"`
			NextCursor *string     `json:"next_cursor"`
		}
		answerOf(t, serverURL+"/api/v1/casefiles?limit=200&project_id="+projectID+cursor, nil, readToken, &page)
		runs = append(runs, page.Items...)
		if page.NextCursor == nil {
			return runs
		}
		cursor = "&cursor=" + *page.NextCursor
	}
}

func projectOf(t *testing.T, serverURL, readToken, key string) storedProject {
	t.Helper()
	var project storedProject
	answerOf(t, serverURL+"/api/v1/projects/"+key, nil, readToken, &project)
	return project
}

const acceptsAnyFindings = `{"rules":[{"subtype":"code_quality","strategy":{"type":"count_by_severity","count_by_severity":{"max_error":1000000,"max_warning":1000000,"max_note":1000000}}}]}`

func gatedToAcceptFindings(t *testing.T, serverURL string, session *http.Cookie, key string) {
	t.Helper()
	status, body := sendJSON(t, http.MethodPut, serverURL+"/api/v1/projects/"+key+"/quality-gate", acceptsAnyFindings, session, "")
	require.Equal(t, http.StatusNoContent, status, string(body))
}

func baselineOf(t *testing.T, serverURL, readToken, key string) []string {
	t.Helper()
	var baseline struct {
		Fingerprints []string `json:"fingerprints"`
	}
	answerOf(t, serverURL+"/api/v1/projects/"+key+"/baseline", nil, readToken, &baseline)
	return baseline.Fingerprints
}

func TestServer_SixtyRunsSentAtOnceAreAllStored(t *testing.T) {
	srv := startRealServer(t)
	session := adminSession(t, srv.URL)
	token := createToken(t, srv.URL, session, `["ingest","project_sync"]`)
	readToken := createToken(t, srv.URL, session, `["read"]`)
	project := createProject(t, srv.URL, session, "busy")
	gatedToAcceptFindings(t, srv.URL, session, "busy")
	submit := sender{api: srv.URL + "/api/v1", token: token}

	const runs = 60
	failures := make([]error, runs)
	var wg sync.WaitGroup
	for i := 0; i < runs; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, failures[i] = submit.run(project.ID, fmt.Sprintf("commit%02d", i), "",
				findingsEvidence(fmt.Sprintf("fingerprint%02d", i)), coverageEvidence(1, 2))
		}()
	}
	wg.Wait()

	for i, failure := range failures {
		assert.NoError(t, failure, "run %d", i)
	}
	stored := runsOfProject(t, srv.URL, readToken, project.ID)
	assert.Len(t, stored, runs, "every run sent is stored")
	commits := map[string]bool{}
	for _, run := range stored {
		commits[run.CommitSHA] = true
		assert.Equal(t, "pass", run.Verdict, run.CommitSHA)
		require.NotNil(t, run.TotalFindings, run.CommitSHA)
		assert.Equal(t, 1, *run.TotalFindings, run.CommitSHA)
	}
	assert.Len(t, commits, runs, "one run for each commit")
	assert.Len(t, baselineOf(t, srv.URL, readToken, "busy"), 1, "the baseline is the findings of one run, not a mix")
}

func TestServer_RunsOfOneCommitLeaveTheLastOneThatStartedWhateverTheOrderTheyEnd(t *testing.T) {
	srv := startRealServer(t)
	session := adminSession(t, srv.URL)
	token := createToken(t, srv.URL, session, `["ingest","project_sync"]`)
	readToken := createToken(t, srv.URL, session, `["read"]`)
	project := createProject(t, srv.URL, session, "again")
	gatedToAcceptFindings(t, srv.URL, session, "again")
	submit := sender{api: srv.URL + "/api/v1", token: token}

	const runs = 6
	opened := make([]string, runs)
	for i := range opened {
		id, err := submit.open(project.ID, "same", startedAt(i+1))
		require.NoError(t, err)
		opened[i] = id
	}
	for _, i := range []int{1, 4, 0, 5, 2, 3} {
		fingerprints := make([]string, 0, i+1)
		for k := 0; k <= i; k++ {
			fingerprints = append(fingerprints, fmt.Sprintf("fingerprint%d", k))
		}
		require.NoError(t, submit.send(opened[i], findingsEvidence(fingerprints...), coverageEvidence(i+1, 10)))
	}

	stored := runsOfProject(t, srv.URL, readToken, project.ID)
	require.Len(t, stored, 1, "the runs of one commit leave one")
	require.NotNil(t, stored[0].TotalFindings)
	assert.Equal(t, runs, *stored[0].TotalFindings, "the one that started last, not the one that ended last")
	figure := projectOf(t, srv.URL, readToken, "again").TotalFindings
	require.NotNil(t, figure)
	assert.Equal(t, runs, *figure)
	assert.Len(t, baselineOf(t, srv.URL, readToken, "again"), runs)
}

func TestServer_ARunThatStartedEarlierAndEndsLaterReplacesNeitherTheFiguresNorTheBaseline(t *testing.T) {
	srv := startRealServer(t)
	session := adminSession(t, srv.URL)
	token := createToken(t, srv.URL, session, `["ingest","project_sync"]`)
	readToken := createToken(t, srv.URL, session, `["read"]`)
	project := createProject(t, srv.URL, session, "slow")
	submit := sender{api: srv.URL + "/api/v1", token: token}

	slow, err := submit.open(project.ID, "slow-commit", startedAt(1))
	require.NoError(t, err)
	fast, err := submit.open(project.ID, "fast-commit", startedAt(2))
	require.NoError(t, err)

	require.NoError(t, submit.send(fast, findingsEvidence("newer"), coverageEvidence(9, 10)))
	require.NoError(t, submit.send(slow, findingsEvidence("older1", "older2", "older3"), coverageEvidence(1, 10)))

	figure := projectOf(t, srv.URL, readToken, "slow").TotalFindings
	require.NotNil(t, figure)
	assert.Equal(t, 1, *figure, "the figures are those of the commit that started last")
	assert.Equal(t, []string{"newer"}, baselineOf(t, srv.URL, readToken, "slow"), "and so is the baseline")
	assert.Len(t, runsOfProject(t, srv.URL, readToken, project.ID), 2, "the slow run is stored all the same")
}
