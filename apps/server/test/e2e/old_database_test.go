//go:build e2e

package e2e_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	oldPersonEmail    = "admin@gavel.local"
	oldPersonPassword = "old-database-password-1!"
)

type storedProject struct {
	Key            string         `json:"key"`
	LatestVerdict  string         `json:"latest_verdict"`
	TotalFindings  *int           `json:"total_findings"`
	SeverityCounts map[string]int `json:"severity_counts"`
}

type storedRun struct {
	ID            string   `json:"id"`
	CommitSHA     string   `json:"commit_sha"`
	Verdict       string   `json:"verdict_outcome"`
	TotalFindings *int     `json:"total_findings"`
	Coverage      *float64 `json:"coverage_percent"`
}

type storedFinding struct {
	Tool        string `json:"tool"`
	Fingerprint string `json:"fingerprint"`
	Severity    string `json:"severity"`
	Status      string `json:"status"`
	CommitSHA   string `json:"commit_sha"`
}

func intOf(n int) *int { return &n }

func floatOf(n float64) *float64 { return &n }

func TestServer_ADatabaseOfTheReleaseV040IsServedByTheServerOfToday(t *testing.T) {
	root := projectRoot(t)
	dump, err := os.ReadFile(filepath.Join(root, "apps", "server", "test", "e2e", "testdata", "v0.4.0.sql"))
	require.NoError(t, err)
	tokenText, err := os.ReadFile(filepath.Join(root, "apps", "server", "test", "e2e", "testdata", "v0.4.0.token"))
	require.NoError(t, err)
	oldToken := strings.TrimSpace(string(tokenText))

	dsn, own := ownDatabase(t, "test_old_release")
	restoreDump(t, dsn, string(dump))
	srv := startServerOn(t, dsn, own)
	api := srv.URL + "/api/v1"
	person := login(t, &http.Client{}, srv.URL, oldPersonEmail, oldPersonPassword)

	var me struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	answerOf(t, api+"/me", person, "", &me)
	assert.Equal(t, oldPersonEmail, me.Email, "the person of the old database signs in with the old password")
	assert.Equal(t, "admin", me.Role)

	var projects struct {
		Items []storedProject `json:"items"`
	}
	answerOf(t, api+"/projects", person, "", &projects)
	require.Len(t, projects.Items, 3)
	byKey := map[string]storedProject{}
	for _, listed := range projects.Items {
		var project storedProject
		answerOf(t, api+"/projects/"+listed.Key, person, "", &project)
		assert.Equal(t, listed.TotalFindings, project.TotalFindings, listed.Key)
		byKey[project.Key] = project
	}
	assert.Equal(t, storedProject{Key: "shop", LatestVerdict: "fail", TotalFindings: intOf(2), SeverityCounts: map[string]int{"error": 1, "warning": 1}}, byKey["shop"])
	assert.Equal(t, storedProject{Key: "clean", LatestVerdict: "pass", TotalFindings: intOf(0), SeverityCounts: map[string]int{}}, byKey["clean"],
		"a project whose tools looked and found nothing has zero findings")
	assert.Equal(t, storedProject{Key: "nobody", LatestVerdict: "pass"}, byKey["nobody"],
		"a project where no tool looked has no count of findings, not zero")

	runsOf := func(key string) map[string]storedRun {
		var project struct {
			ID string `json:"id"`
		}
		answerOf(t, api+"/projects/"+key, person, "", &project)
		var page struct {
			Items []storedRun `json:"items"`
		}
		answerOf(t, api+"/casefiles?project_id="+project.ID, person, "", &page)
		runs := map[string]storedRun{}
		for _, run := range page.Items {
			runs[run.CommitSHA] = run
		}
		return runs
	}
	shop := runsOf("shop")
	require.Len(t, shop, 2)
	assert.Equal(t, "fail", shop["aaa111"].Verdict)
	assert.Equal(t, intOf(2), shop["aaa111"].TotalFindings, "the finding two tools repeated counts once")
	assert.Equal(t, floatOf(60), shop["aaa111"].Coverage, "coverage from two sources is one figure over their lines")
	assert.Equal(t, "fail", shop["bbb222"].Verdict)
	assert.Equal(t, intOf(2), shop["bbb222"].TotalFindings)
	assert.Equal(t, floatOf(70), shop["bbb222"].Coverage)

	nobody := runsOf("nobody")
	require.Len(t, nobody, 2)
	for _, commit := range []string{"n1", "n2"} {
		assert.Equal(t, "pass", nobody[commit].Verdict, commit)
		assert.Nil(t, nobody[commit].TotalFindings, "%s: nobody looked for findings, so there is no count", commit)
		assert.Equal(t, floatOf(50), nobody[commit].Coverage, commit)
	}
	clean := runsOf("clean")
	require.Len(t, clean, 1)
	assert.Equal(t, intOf(0), clean["k1"].TotalFindings)

	var detail struct {
		Rulings []struct {
			Subtype string `json:"subtype"`
			Passed  bool   `json:"passed"`
			Detail  string `json:"detail"`
		} `json:"rulings"`
	}
	answerOf(t, api+"/casefiles/"+shop["aaa111"].ID, person, "", &detail)
	require.Len(t, detail.Rulings, 2)
	assert.Equal(t, "code_quality", detail.Rulings[0].Subtype)
	assert.False(t, detail.Rulings[0].Passed)
	assert.Equal(t, "3 findings", detail.Rulings[0].Detail, "the ruling says what the old release said")
	assert.Equal(t, "coverage", detail.Rulings[1].Subtype)
	assert.True(t, detail.Rulings[1].Passed)

	findingsOf := func(query string) map[string]storedFinding {
		var page struct {
			Items []storedFinding `json:"items"`
		}
		answerOf(t, api+"/findings?"+query, person, "", &page)
		found := map[string]storedFinding{}
		for _, finding := range page.Items {
			found[finding.Tool+"/"+finding.Fingerprint] = finding
		}
		require.Len(t, found, len(page.Items), "each finding once")
		return found
	}
	first := findingsOf("casefile_id=" + shop["aaa111"].ID)
	assert.Equal(t, map[string]storedFinding{
		"solo/alone": {Tool: "solo", Fingerprint: "alone", Severity: "note", Status: "not_compared", CommitSHA: "aaa111"},
		"alpha/same": {Tool: "alpha", Fingerprint: "same", Severity: "error", Status: "not_compared", CommitSHA: "aaa111"},
	}, first, "a finding two tools repeated is one, with the worse severity; a run the release did not compare says not_compared")
	second := findingsOf("casefile_id=" + shop["bbb222"].ID)
	assert.Equal(t, map[string]storedFinding{
		"zed/same":    {Tool: "zed", Fingerprint: "same", Severity: "warning", Status: "not_compared", CommitSHA: "bbb222"},
		"fresh/fresh": {Tool: "fresh", Fingerprint: "fresh", Severity: "error", Status: "not_compared", CommitSHA: "bbb222"},
	}, second)

	var baseline struct {
		Fingerprints []string `json:"fingerprints"`
		HasPrevious  bool     `json:"has_previous"`
	}
	answerOf(t, api+"/projects/shop/baseline", person, "", &baseline)
	assert.Equal(t, []string{"same"}, baseline.Fingerprints)
	assert.True(t, baseline.HasPrevious)

	var pleadings struct {
		Items []struct {
			Number     int    `json:"number"`
			Title      string `json:"title"`
			ProjectKey string `json:"project_key"`
			CommitSHA  string `json:"commit_sha"`
			CaseFileID string `json:"case_file_id"`
		} `json:"items"`
	}
	answerOf(t, api+"/pleadings", person, "", &pleadings)
	require.Len(t, pleadings.Items, 1)
	assert.Equal(t, 7, pleadings.Items[0].Number)
	assert.Equal(t, "Add checkout", pleadings.Items[0].Title)
	assert.Equal(t, "shop", pleadings.Items[0].ProjectKey)
	assert.Equal(t, "bbb222", pleadings.Items[0].CommitSHA)

	var project struct {
		ID string `json:"id"`
	}
	answerOf(t, api+"/projects/shop", person, "", &project)
	status, body := sendJSON(t, http.MethodPut, api+"/projects/shop/quality-gate", acceptsAnyFindings, person, "")
	require.Equal(t, http.StatusNoContent, status, string(body))
	status, body = sendJSON(t, http.MethodPost, api+"/casefiles",
		fmt.Sprintf(`{"project_id":"%s","commit_sha":"ccc333","branch":"main"}`, project.ID), nil, oldToken)
	require.Equal(t, http.StatusCreated, status, "the token of the old database opens a run: %s", body)
	var opened struct {
		CaseFileID string `json:"case_file_id"`
	}
	require.NoError(t, json.Unmarshal(body, &opened))
	evidence := func(payload string) {
		status, body := sendJSON(t, http.MethodPost, api+"/casefiles/"+opened.CaseFileID+"/evidence", payload, nil, oldToken)
		require.Equal(t, http.StatusCreated, status, string(body))
	}
	evidence(`{"subtype":"code_quality","source":"lint-a","collected_at":"2026-01-02T00:00:00Z","findings":[
		{"tool":"zed","rule_id":"r","severity":"warning","file_path":"b.go","line":3,"message":"m","fingerprint":"same"},
		{"tool":"zed","rule_id":"r","severity":"error","file_path":"n.go","line":1,"message":"m","fingerprint":"brandnew"}]}`)
	evidence(`{"subtype":"coverage","source":"unit","collected_at":"2026-01-02T00:00:00Z","coverage":{"covered_lines":8,"total_lines":10,"by_language":[]}}`)
	status, body = sendJSON(t, http.MethodPost, api+"/casefiles/"+opened.CaseFileID+"/finalize", `{"tests":"passed"}`, nil, oldToken)
	require.Equal(t, http.StatusOK, status, string(body))

	onTop := findingsOf("casefile_id=" + opened.CaseFileID)
	assert.Equal(t, "existing", onTop["zed/same"].Status, "what the baseline of the old database knew is not new")
	assert.Equal(t, "new", onTop["zed/brandnew"].Status)
	var top storedRun
	answerOf(t, api+"/casefiles/"+opened.CaseFileID, person, "", &top)
	assert.Equal(t, intOf(2), top.TotalFindings)
	assert.Equal(t, floatOf(80), top.Coverage)
	answerOf(t, api+"/projects/shop/baseline", person, "", &baseline)
	assert.ElementsMatch(t, []string{"same", "brandnew"}, baseline.Fingerprints)
}
