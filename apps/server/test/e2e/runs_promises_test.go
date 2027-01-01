//go:build e2e

package e2e_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const unknownIdentifier = "00000000-0000-4000-8000-000000000000"

func rnCommits(runs []map[string]any) []string {
	commits := make([]string, 0, len(runs))
	for _, run := range runs {
		commits = append(commits, run["commit_sha"].(string))
	}
	return commits
}

func rnListed(t *testing.T, c caller, query string) []map[string]any {
	t.Helper()
	return gprItems(t, c, "/casefiles?"+query)
}

func rnRun(t *testing.T, c caller, id string) map[string]any {
	t.Helper()
	return gprRead(t, c, "/casefiles/"+id)
}

func rnInList(t *testing.T, c caller, projectID, id string) map[string]any {
	t.Helper()
	for _, run := range rnListed(t, c, "project_id="+projectID) {
		if run["id"] == id {
			return run
		}
	}
	t.Fatalf("run %s is not in the list of the project", id)
	return nil
}

func rnStoredBeforeAsIncomplete(t *testing.T, s *tokensServer, run, detail string) {
	t.Helper()
	ctx := context.Background()
	_, err := s.db.ExecContext(ctx, `UPDATE casefiles SET verdict_outcome = 'pass' WHERE id = $1`, run)
	require.NoError(t, err)
	_, err = s.db.ExecContext(ctx, `UPDATE rulings SET passed = 1, state = 'incomplete', detail = $2 WHERE casefile_id = $1 AND subtype = 'tool_execution'`, run, detail)
	require.NoError(t, err)
}

func TestServer_RunsPromises(t *testing.T) {
	s := gprStart(t)
	administrator := s.asSession(s.admin)
	reader := s.asToken(s.mint(t, administrator, []string{"read"}, 0).Token)
	ingesting := s.asToken(s.mint(t, administrator, []string{"ingest"}, 0).Token)
	strict := []string{gprSeverityRule(0, 5, 0), gprCoverageRule(80)}

	t.Run("runs-01", func(t *testing.T) {
		ungated := ppProject(t, s, "rn01-nogate")
		gated := ppProject(t, s, "rn01-gate", strict...)
		evidence := []string{gprFindings("warning", "w01"), coverageEvidence(10, 100)}
		judgedByGate, _ := gprRecord(t, administrator, gated, gprRunRequest{commit: "m1", evidence: evidence})
		id, finalized := gprRecord(t, administrator, ungated, gprRunRequest{commit: "m1", evidence: evidence})

		require.Equal(t, "pass", gprOutcome(finalized))
		assert.Equal(t, false, rnRun(t, administrator, id)["judged_by_gate"])
		assert.Equal(t, false, rnInList(t, administrator, ungated, id)["judged_by_gate"])
		assert.Equal(t, true, rnRun(t, administrator, judgedByGate)["judged_by_gate"], "the same run under a gate is judged by it")
	})

	t.Run("runs-02", func(t *testing.T) {
		id := ppProject(t, s, "rn02", gprSeverityRule(5, 5, 5))
		open, _ := gprRecord(t, administrator, id, gprRunRequest{commit: "m1", leaveOpen: true, evidence: []string{gprFindings("note", "n02")}})
		done, _ := gprRecord(t, administrator, id, gprRunRequest{commit: "m2", evidence: []string{gprFindings("note", "n02"), coverageEvidence(90, 100)}})

		assert.Equal(t, "", rnRun(t, administrator, open)["verdict_outcome"])
		assert.Equal(t, "", rnInList(t, administrator, id, open)["verdict_outcome"])
		assert.Equal(t, "pass", rnRun(t, administrator, done)["verdict_outcome"], "a finished one has its verdict")
	})

	t.Run("runs-03 and runs-04", func(t *testing.T) {
		id := ppProject(t, s, "rn03")
		onlyCoverage, _ := gprRecord(t, administrator, id, gprRunRequest{commit: "m1", evidence: []string{coverageEvidence(90, 100)}})
		onlyFindings, _ := gprRecord(t, administrator, id, gprRunRequest{commit: "m2", evidence: []string{gprFindings("note", "n03")}})

		for _, run := range []map[string]any{rnRun(t, administrator, onlyCoverage), rnInList(t, administrator, id, onlyCoverage)} {
			require.Contains(t, run, "total_findings")
			assert.Nil(t, run["total_findings"], "nobody looked for findings")
			assert.EqualValues(t, 90, run["coverage_percent"])
		}
		for _, run := range []map[string]any{rnRun(t, administrator, onlyFindings), rnInList(t, administrator, id, onlyFindings)} {
			assert.Nil(t, run["coverage_percent"], "nothing measured coverage")
			assert.EqualValues(t, 1, run["total_findings"])
		}
	})

	t.Run("runs-05", func(t *testing.T) {
		id := ppProject(t, s, "rn05")
		partial, _ := gprRecord(t, administrator, id, gprRunRequest{commit: "m1", evidence: []string{gprFindings("note", "n05"), gprToolFailure("semgrep", "timed out on 3 files", true)}})
		whole, _ := gprRecord(t, administrator, id, gprRunRequest{commit: "m2", evidence: []string{gprFindings("note", "n05"), gprToolsRan()}})
		rnStoredBeforeAsIncomplete(t, s, partial, "incomplete analysis — semgrep: timed out on 3 files")

		assert.Equal(t, true, rnRun(t, administrator, partial)["incomplete"])
		assert.Equal(t, true, rnInList(t, administrator, id, partial)["incomplete"])
		assert.Equal(t, "pass", rnRun(t, administrator, partial)["verdict_outcome"], "it passed")
		assert.Equal(t, false, rnRun(t, administrator, whole)["incomplete"])
	})

	t.Run("runs-07", func(t *testing.T) {
		id := ppProject(t, s, "rn07")
		normal, _ := gprRecord(t, administrator, id, gprRunRequest{commit: "m1", evidence: []string{gprFindings("note", "n07")}})
		absolute, _ := gprRecord(t, administrator, id, gprRunRequest{commit: "m2", absolute: true, evidence: []string{gprFindings("note", "n07")}})

		assert.Equal(t, true, rnRun(t, administrator, absolute)["absolute"])
		assert.Equal(t, true, rnInList(t, administrator, id, absolute)["absolute"])
		assert.Equal(t, false, rnRun(t, administrator, normal)["absolute"])
		assert.Equal(t, false, rnInList(t, administrator, id, normal)["absolute"])
	})

	t.Run("runs-11", func(t *testing.T) {
		other := gprOtherOrganization(t, s, "runs-other")
		otherProject := gprProjectAs(t, other, "rn11-secret")
		secret, _ := gprRecord(t, other, otherProject, gprRunRequest{commit: "secret-commit", branch: "secret-branch", evidence: []string{gprFindings("note", "n11")}})
		require.Equal(t, "secret-commit", rnRun(t, other, secret)["commit_sha"], "the other organization sees it")

		status, body := administrator.send(t, get("/casefiles/"+secret))
		missingStatus, missing := administrator.send(t, get("/casefiles/"+unknownIdentifier))
		listedStatus, listed := administrator.send(t, get("/casefiles?project_id="+otherProject))

		assert.Equal(t, http.StatusNotFound, status, string(body))
		assert.Equal(t, http.StatusNotFound, missingStatus)
		assert.Equal(t, gprProblemText(t, missing), gprProblemText(t, body))
		assert.NotContains(t, string(body), "secret")
		assert.Equal(t, http.StatusNotFound, listedStatus, string(listed))
	})

	t.Run("runs-12", func(t *testing.T) {
		id := ppProject(t, s, "rn12")
		run, _ := gprRecord(t, administrator, id, gprRunRequest{commit: "m1", evidence: []string{gprFindings("note", "n12")}})
		reads := []apiRequest{get("/casefiles?project_id=" + id), get("/projects/rn12/casefiles"), get("/casefiles/" + run)}

		for _, r := range reads {
			status, body := ingesting.send(t, r)
			assert.Equal(t, http.StatusForbidden, status, "%s: %s", r.path, body)
			assert.Equal(t, http.StatusOK, reader.status(t, r), "a token that reads can read %s", r.path)
		}
	})

	t.Run("runs-13", func(t *testing.T) {
		id := ppProject(t, s, "rn13")
		run, _ := gprRecord(t, administrator, id, gprRunRequest{commit: "m1", leaveOpen: true, evidence: []string{gprFindings("note", "n13")}})
		administrator.expect(t, http.StatusNoContent, apiRequest{http.MethodPost, "/casefiles/" + run + "/source", `{"files":[{"path":"n13.go","content":"package before"}]}`})
		administrator.expect(t, http.StatusOK, apiRequest{http.MethodPost, "/casefiles/" + run + "/finalize", `{"tests":"passed"}`})
		before := administrator.expect(t, http.StatusOK, get("/casefiles/"+run+"/source?path=n13.go"))
		require.Contains(t, string(before), "package before")

		status, body := administrator.send(t, apiRequest{http.MethodPost, "/casefiles/" + run + "/source", `{"files":[{"path":"n13.go","content":"package after"}]}`})

		assert.Equal(t, http.StatusConflict, status, string(body))
		assert.Equal(t, string(before), string(administrator.expect(t, http.StatusOK, get("/casefiles/"+run+"/source?path=n13.go"))))
	})

	t.Run("runs-16", func(t *testing.T) {
		id := ppProject(t, s, "rn16")
		scope := map[string]any{"pattern": "//app/...", "excludes": []string{"//app/gen/..."}}
		run, _ := gprRecord(t, administrator, id, gprRunRequest{commit: "scoped-commit", branch: "scoped-branch", scope: scope, evidence: []string{gprFindings("note", "n16")}})

		detail := rnRun(t, administrator, run)

		assert.Equal(t, map[string]any{"pattern": "//app/...", "excludes": []any{"//app/gen/..."}}, detail["scope"])
		assert.Equal(t, "scoped-commit", detail["commit_sha"])
		assert.Equal(t, "scoped-branch", detail["branch"])
	})

	t.Run("runs-17", func(t *testing.T) {
		first := ppProject(t, s, "rn17-a")
		second := ppProject(t, s, "rn17-b")
		administrator.expect(t, http.StatusCreated, gprCreate("rn17"))
		administrator.expect(t, http.StatusNoContent, gprAdd("rn17", first))
		administrator.expect(t, http.StatusNoContent, gprAdd("rn17", second))
		idA, _ := gprRecord(t, administrator, first, gprRunRequest{commit: "ca", evidence: []string{gprFindings("note", "n17a")}})
		idB, _ := gprRecord(t, administrator, second, gprRunRequest{commit: "cb", evidence: []string{gprFindings("note", "n17b")}})

		projectOf := map[string]string{}
		for _, run := range rnListed(t, administrator, "gavelspace=rn17") {
			projectOf[run["id"].(string)] = run["project_key"].(string)
		}

		assert.Equal(t, map[string]string{idA: "rn17-a", idB: "rn17-b"}, projectOf)
	})

	t.Run("runs-18 runs-19 and runs-20", func(t *testing.T) {
		id := ppProject(t, s, "rn18")
		gprRecord(t, administrator, id, gprRunRequest{commit: "c1", startedAt: "2026-01-01T10:00:00Z"})
		second, _ := gprRecord(t, administrator, id, gprRunRequest{commit: "c2", startedAt: "2026-01-01T11:00:00Z"})
		again, _ := gprRecord(t, administrator, id, gprRunRequest{commit: "c1", startedAt: "2026-01-01T12:00:00Z"})
		ids := func(runs []map[string]any) []string {
			found := make([]string, 0, len(runs))
			for _, run := range runs {
				found = append(found, run["id"].(string))
			}
			return found
		}

		assert.Equal(t, []string{second, again}, ids(rnListed(t, administrator, "project_id="+id+"&branch=main")), "runs-18: judging c1 again does not move it above c2")
		assert.Equal(t, []string{again, second}, ids(rnListed(t, administrator, "project_id="+id)), "without a branch the list is by start, so c1 is first")

		gprRecord(t, administrator, id, gprRunRequest{commit: "d1", branch: "dev", startedAt: "2026-01-01T13:00:00Z"})
		assert.Equal(t, "d1", rnCommits(rnListed(t, administrator, "project_id="+id))[0], "runs-19: the run that started last is the first")
		assert.Equal(t, []string{"d1"}, rnCommits(rnListed(t, administrator, "project_id="+id+"&branch=dev")), "runs-20: only the runs of dev")
		assert.Equal(t, []string{second, again}, ids(rnListed(t, administrator, "project_id="+id+"&branch=main")), "runs-20: and main has none of dev")
	})

	t.Run("runs-21", func(t *testing.T) {
		id := ppProject(t, s, "rn21")
		normal, _ := gprRecord(t, administrator, id, gprRunRequest{commit: "normal", evidence: []string{gprFindings("note", "n21")}})
		gprRecord(t, administrator, id, gprRunRequest{commit: "absolute", absolute: true, evidence: []string{gprFindings("note", "n21")}})
		gprRecord(t, administrator, id, gprRunRequest{commit: "unfinished", leaveOpen: true})
		require.ElementsMatch(t, []string{"normal", "absolute", "unfinished"}, rnCommits(rnListed(t, administrator, "project_id="+id)))

		state := rnListed(t, administrator, "project_id="+id+"&only_state=true")

		require.Len(t, state, 1)
		assert.Equal(t, normal, state[0]["id"])
	})

	t.Run("runs-22 and runs-23", func(t *testing.T) {
		id := ppProject(t, s, "rn22")
		status, body := administrator.send(t, get("/casefiles"))
		assert.Equal(t, http.StatusBadRequest, status, string(body))
		assert.Equal(t, http.StatusOK, administrator.status(t, get("/casefiles?project_id="+id)))
		assert.Empty(t, rnListed(t, administrator, "project_id="+id), "a project without runs is an empty list")

		status, body = administrator.send(t, get("/casefiles?project_id="+unknownIdentifier))
		assert.Equal(t, http.StatusNotFound, status, string(body))
		status, body = administrator.send(t, get("/casefiles?gavelspace=rn22-nobody-created-this"))
		assert.Equal(t, http.StatusNotFound, status, string(body))
	})

	t.Run("runs-26", func(t *testing.T) {
		id := ppProject(t, s, "rn26")
		for _, commit := range []string{"c1", "c2", "c3"} {
			gprRecord(t, administrator, id, gprRunRequest{commit: commit})
		}
		firstPage := gprRead(t, administrator, "/casefiles?project_id="+id+"&limit=2")
		cursor := firstPage["next_cursor"].(string)
		secondPage := gprRead(t, administrator, "/casefiles?project_id="+id+"&limit=2&cursor="+url.QueryEscape(cursor))
		require.Len(t, secondPage["items"], 1, "a cursor that the server gave is accepted")

		status, body := administrator.send(t, get("/casefiles?project_id="+id+"&cursor=zzz"))

		assert.Equal(t, http.StatusBadRequest, status, string(body))
	})

	t.Run("runs-27", func(t *testing.T) {
		id := ppProject(t, s, "rn27")
		twice := gprFindings("warning", "w27")
		sameFindingFromOtherTool := `{"subtype":"code_quality","source":"other-lint","collected_at":"2026-01-01T00:00:00Z","findings":[` + twice[len(`{"subtype":"code_quality","source":"lint","collected_at":"2026-01-01T00:00:00Z","findings":[`):len(twice)-2] + `]}`
		run, _ := gprRecord(t, administrator, id, gprRunRequest{commit: "m1", evidence: []string{twice, sameFindingFromOtherTool}})

		assert.EqualValues(t, 1, rnRun(t, administrator, run)["total_findings"])
		assert.Len(t, gprItems(t, administrator, "/findings?casefile_id="+run), 1)
	})

	t.Run("runs-28", func(t *testing.T) {
		id := ppProject(t, s, "rn28")
		other := ppProject(t, s, "rn28-other")
		stale, _ := gprRecord(t, administrator, id, gprRunRequest{commit: "stale", leaveOpen: true})
		recent, _ := gprRecord(t, administrator, id, gprRunRequest{commit: "recent", leaveOpen: true})
		judged, _ := gprRecord(t, administrator, id, gprRunRequest{commit: "judged", evidence: []string{gprFindings("note", "n28")}})
		strangers, _ := gprRecord(t, administrator, other, gprRunRequest{commit: "stranger", leaveOpen: true})
		age := func(run, interval string) {
			_, err := s.db.ExecContext(context.Background(), fmt.Sprintf(`UPDATE casefiles SET created_at = to_char(((created_at::timestamptz) AT TIME ZONE 'UTC') - interval '%s', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"') WHERE id = $1`, interval), run)
			require.NoError(t, err)
		}
		age(stale, "25 hours")
		age(recent, "23 hours")
		age(judged, "30 hours")
		age(strangers, "25 hours")
		require.Len(t, rnListed(t, administrator, "project_id="+id), 3)

		gprRecord(t, administrator, id, gprRunRequest{commit: "opening", leaveOpen: true})

		var ids []string
		for _, run := range rnListed(t, administrator, "project_id="+id) {
			ids = append(ids, run["id"].(string))
		}
		assert.NotContains(t, ids, stale)
		assert.Contains(t, ids, recent)
		assert.Contains(t, ids, judged)
		assert.Len(t, ids, 3)
		assert.Len(t, rnListed(t, administrator, "project_id="+other), 1, "the project that opened nothing keeps its own")
	})

	t.Run("runs-29", func(t *testing.T) {
		scoped := func(pattern string, excludes ...string) map[string]any {
			scope := map[string]any{"pattern": pattern}
			if len(excludes) > 0 {
				scope["excludes"] = excludes
			}
			return scope
		}
		newest := map[string]float64{}
		trendOf := func(t *testing.T, key string) (summary map[string]any, text string) {
			t.Helper()
			args := []string{"trends", "--project=" + key, "--server=" + s.url, "--token=" + reader.bearer}
			stdout, stderr, exit := runGavel(t, t.TempDir(), append(args, "--json")...)
			require.Equal(t, 0, exit, "stdout: %s\nstderr: %s", stdout, stderr)
			var answer struct {
				Summary map[string]any `json:"summary"`
				Runs    []struct {
					CoveragePercent *float64 `json:"coverage_percent"`
				} `json:"runs"`
			}
			require.NoError(t, json.Unmarshal([]byte(stdout), &answer), stdout)
			require.NotEmpty(t, answer.Runs)
			require.NotNil(t, answer.Runs[0].CoveragePercent, "the newest run shows its percentage: %s", stdout)
			newest[key] = *answer.Runs[0].CoveragePercent
			plain, stderr, exit := runGavel(t, t.TempDir(), args...)
			require.Equal(t, 0, exit, "stdout: %s\nstderr: %s", plain, stderr)
			return answer.Summary, plain
		}
		twoRuns := func(t *testing.T, key string, before, after map[string]any, beforeCovered, afterCovered int) (map[string]any, string) {
			t.Helper()
			id := ppProject(t, s, key)
			for position, each := range []struct {
				scope   map[string]any
				covered int
			}{{before, beforeCovered}, {after, afterCovered}} {
				gprRecord(t, administrator, id, gprRunRequest{commit: fmt.Sprintf("%s-%d", key, position), scope: each.scope, evidence: []string{gprToolsRan(), coverageEvidence(each.covered, 100)}})
			}
			return trendOf(t, key)
		}

		same, sameText := twoRuns(t, "rn29-same", scoped("//app/..."), scoped("//app/..."), 50, 60)
		require.NotNil(t, same["coverage"], "two runs of the same scope show their change")
		assert.Equal(t, 10.0, same["coverage"].(map[string]any)["change"])
		assert.Equal(t, 60.0, same["coverage"].(map[string]any)["latest"])
		assert.Contains(t, sameText, "Coverage: 60.0%")

		narrowed, narrowedText := twoRuns(t, "rn29-narrowed", scoped("//app/..."), scoped("//app/api/..."), 50, 70)
		assert.Nil(t, narrowed["coverage"], "another part of the project is not a change: %v", narrowed)
		assert.NotContains(t, narrowedText, "Coverage: ")
		assert.Equal(t, 70.0, newest["rn29-narrowed"])
		assert.Contains(t, narrowedText, "70.0%")

		excluded, excludedText := twoRuns(t, "rn29-excluded", scoped("//app/..."), scoped("//app/...", "//app/gen/..."), 50, 70)
		assert.Nil(t, excluded["coverage"], "an exclusion alone is another part: %v", excluded)
		assert.NotContains(t, excludedText, "Coverage: ")
		assert.Equal(t, 70.0, newest["rn29-excluded"])
		assert.Contains(t, excludedText, "70.0%")

		widened, widenedText := twoRuns(t, "rn29-widened", scoped("//app/api/..."), scoped("//app/..."), 70, 50)
		assert.Nil(t, widened["coverage"], "widening is another part too: %v", widened)
		assert.Equal(t, 50.0, newest["rn29-widened"])
		assert.Contains(t, widenedText, "50.0%")
	})
}
