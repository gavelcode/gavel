//go:build e2e

package e2e_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeGitHub struct {
	mutex    sync.Mutex
	server   *httptest.Server
	checks   []map[string]any
	comments []string
	requests []string
	token    string
}

func startFakeGitHub(t *testing.T) *fakeGitHub {
	t.Helper()
	fake := &fakeGitHub{}
	fake.server = httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(fake.server.Close)
	return fake
}

func (fake *fakeGitHub) serve(writer http.ResponseWriter, request *http.Request) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	body, _ := io.ReadAll(request.Body)
	fake.requests = append(fake.requests, request.Method+" "+request.URL.Path)
	fake.token = request.Header.Get("Authorization")
	reply := func(value any) {
		writer.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(writer).Encode(value)
	}
	path := request.URL.Path
	switch {
	case request.Method == http.MethodPost && strings.HasSuffix(path, "/check-runs"):
		var created map[string]any
		_ = json.Unmarshal(body, &created)
		fake.checks = append(fake.checks, created)
		reply(map[string]any{"id": len(fake.checks), "html_url": fmt.Sprintf("%s/check/%d", fake.server.URL, len(fake.checks))})
	case request.Method == http.MethodPatch && strings.Contains(path, "/check-runs/"):
		reply(map[string]any{"id": 1})
	case request.Method == http.MethodGet && strings.HasSuffix(path, "/comments"):
		listed := make([]map[string]any, 0, len(fake.comments))
		for position, comment := range fake.comments {
			listed = append(listed, map[string]any{"id": position + 1, "body": comment})
		}
		reply(listed)
	case request.Method == http.MethodPost && strings.HasSuffix(path, "/comments"):
		var created struct {
			Body string `json:"body"`
		}
		_ = json.Unmarshal(body, &created)
		fake.comments = append(fake.comments, created.Body)
		reply(map[string]any{"id": len(fake.comments)})
	case request.Method == http.MethodPatch && strings.Contains(path, "/issues/comments/"):
		var edited struct {
			Body string `json:"body"`
		}
		_ = json.Unmarshal(body, &edited)
		var id int
		_, _ = fmt.Sscanf(path[strings.LastIndex(path, "/")+1:], "%d", &id)
		if id >= 1 && id <= len(fake.comments) {
			fake.comments[id-1] = edited.Body
		}
		reply(map[string]any{"id": id})
	default:
		http.NotFound(writer, request)
	}
}

func (fake *fakeGitHub) conclusionOfTheLastCheck(t *testing.T) (string, string) {
	t.Helper()
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	require.NotEmpty(t, fake.checks, "no check was sent; requests: %v", fake.requests)
	last := fake.checks[len(fake.checks)-1]
	output, _ := last["output"].(map[string]any)
	summary, _ := output["summary"].(string)
	conclusion, _ := last["conclusion"].(string)
	return conclusion, summary
}

func reportEnvironment(fake *fakeGitHub) []string {
	return []string{"GITHUB_API_URL=" + fake.server.URL}
}

func TestReport_NoGreenCheckIsPublishedForAProjectThatWasNotJudged(t *testing.T) {
	workspace := usableWorkspace(t)
	config := declared(t, "one-not-judged", declaration(
		projectGate("good", "//clean/...", "go: [golangci-lint, archtest]"),
		projectGate("bad", "//ghost/...", "go: [golangci-lint, archtest]"),
	))
	judged := runGavelInDir(t, workspace, "judge", "--config="+config, "--commit=c1", "--branch=main", "--no-baseline-update", "--json")
	require.Equal(t, 1, judged.ExitCode, "stderr: %s", judged.Stderr)
	fake := startFakeGitHub(t)

	reported := runGavelWithEnvironment(t, workspace, reportEnvironment(fake), "report", "--github-token=secret", "--repo=octo/repo", "--commit=c1")

	conclusion, summary := fake.conclusionOfTheLastCheck(t)
	assert.Equal(t, "failure", conclusion, "stdout: %s\nstderr: %s", reported.Stdout, reported.Stderr)
	assert.Contains(t, summary, "not judged")
	assert.Contains(t, summary, "bad")
}

func TestReport_AProjectThatPassedHasAGreenCheck(t *testing.T) {
	workspace := usableWorkspace(t)
	config := declared(t, "all-judged", declaration(projectGate("good", "//clean/...", "go: [golangci-lint, archtest]")))
	judged := runGavelInDir(t, workspace, "judge", "--config="+config, "--commit=c1", "--branch=main", "--no-baseline-update", "--json")
	require.Equal(t, 0, judged.ExitCode, "stdout: %s\nstderr: %s", judged.Stdout, judged.Stderr)
	fake := startFakeGitHub(t)

	reported := runGavelWithEnvironment(t, workspace, reportEnvironment(fake), "report", "--github-token=secret", "--repo=octo/repo", "--commit=c1")

	conclusion, _ := fake.conclusionOfTheLastCheck(t)
	assert.Equal(t, "success", conclusion, "stdout: %s\nstderr: %s", reported.Stdout, reported.Stderr)
	assert.Equal(t, "Bearer secret", fake.token)
}

func TestReport_ThereIsOneCommentForEachNameOfCheck(t *testing.T) {
	workspace := usableWorkspace(t)
	config := declared(t, "comments", declaration(projectGate("good", "//clean/...", "go: [golangci-lint, archtest]")))
	judged := runGavelInDir(t, workspace, "judge", "--config="+config, "--commit=c1", "--branch=main", "--no-baseline-update", "--json")
	require.Equal(t, 0, judged.ExitCode, "stdout: %s\nstderr: %s", judged.Stdout, judged.Stderr)
	fake := startFakeGitHub(t)
	report := func(name string) {
		result := runGavelWithEnvironment(t, workspace, reportEnvironment(fake), "report", "--github-token=secret", "--repo=octo/repo", "--commit=c1", "--pr=5", "--check-name="+name)
		require.Equal(t, 0, result.ExitCode, "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
	}

	report("unit")
	report("unit")
	fake.mutex.Lock()
	afterTheSameName := len(fake.comments)
	fake.mutex.Unlock()
	report("integration")

	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	assert.Equal(t, 1, afterTheSameName, "the same check name amends its comment")
	assert.Len(t, fake.comments, 2, "another check name has a comment of its own")
}

func TestReport_RefusesAnAddressWhereTheTokenMustNotTravel(t *testing.T) {
	workspace := usableWorkspace(t)

	result := runGavelWithEnvironment(t, workspace, []string{"GITHUB_API_URL=http://api.example.com"}, "report", "--github-token=secret", "--repo=octo/repo", "--commit=c1")

	assert.Equal(t, 1, result.ExitCode)
	assert.Contains(t, result.Stdout+result.Stderr, "GITHUB_API_URL")
}
