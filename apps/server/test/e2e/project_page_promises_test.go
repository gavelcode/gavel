//go:build e2e

package e2e_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func ppProject(t *testing.T, s *tokensServer, key string, rules ...string) string {
	t.Helper()
	id := gprProject(t, s, key)
	if len(rules) > 0 {
		gprSetGate(t, s, key, rules...)
	}
	return id
}

func ppRules(t *testing.T, c caller, key string) string {
	t.Helper()
	encoded, err := json.Marshal(gprRead(t, c, "/projects/"+key)["quality_gate_rules"])
	require.NoError(t, err)
	return string(encoded)
}

func ppField(t *testing.T, c caller, key, field string) any {
	t.Helper()
	return gprRead(t, c, "/projects/"+key)[field]
}

func ppCounters(finalized map[string]any) (newFindings, existing float64) {
	counters := finalized["counters"].(map[string]any)
	return counters["new_count"].(float64), counters["existing_count"].(float64)
}

func ppFiles(count int, prefix string) []string {
	fingerprints := make([]string, 0, count)
	for i := range count {
		fingerprints = append(fingerprints, fmt.Sprintf("%s-%02d", prefix, i))
	}
	return fingerprints
}

func TestServer_ProjectPagePromises(t *testing.T) {
	s := gprStart(t)
	administrator := s.asSession(s.admin)
	viewer := s.asSession(s.newPerson(t, "viewer").Session)
	maintainer := s.asSession(s.newPerson(t, "maintainer").Session)
	syncToken := s.mint(t, administrator, []string{"project_sync"}, 0).Token
	syncing := s.asToken(syncToken)
	ingestAndSync := s.asToken(s.mint(t, administrator, []string{"ingest", "project_sync"}, 0).Token)
	ingesting := s.asToken(s.mint(t, administrator, []string{"ingest"}, 0).Token)
	notAdministrators := map[string]caller{"viewer": viewer, "maintainer": maintainer}
	strict := []string{gprSeverityRule(0, 5, 0), gprCoverageRule(80)}

	t.Run("project-page-01", func(t *testing.T) {
		id := ppProject(t, s, "pp01", strict...)
		_, onMain := gprRecord(t, administrator, id, gprRunRequest{commit: "m1", evidence: []string{gprFindings("warning", "w01"), coverageEvidence(90, 100)}})
		require.Equal(t, "pass", gprOutcome(onMain))

		_, onBranch := gprRecord(t, administrator, id, gprRunRequest{commit: "f1", branch: "feature", evidence: []string{gprFindings("error", "e01", "w01"), coverageEvidence(50, 100)}})

		require.Equal(t, "fail", gprOutcome(onBranch), "the branch does fail")
		project := gprRead(t, administrator, "/projects/pp01")
		assert.Equal(t, "pass", project["latest_verdict"])
		assert.EqualValues(t, 1, project["total_findings"], "the findings are the ones of main")
		assert.Equal(t, true, project["judged_by_gate"])
	})

	t.Run("project-page-02", func(t *testing.T) {
		ungated := ppProject(t, s, "pp02-nogate")
		gated := ppProject(t, s, "pp02-gate", gprSeverityRule(5, 5, 5))
		run := gprRunRequest{commit: "m1", evidence: []string{gprFindings("error", "e02")}}
		gprRecord(t, administrator, gated, run)
		_, finalized := gprRecord(t, administrator, ungated, run)
		require.Equal(t, "pass", gprOutcome(finalized), "nothing was demanded")

		assert.Equal(t, false, ppField(t, administrator, "pp02-nogate", "judged_by_gate"))
		assert.Equal(t, true, ppField(t, administrator, "pp02-gate", "judged_by_gate"), "the same run under a gate is judged by it")
		items := gprItems(t, administrator, "/projects")
		for _, item := range items {
			if item["key"] == "pp02-nogate" {
				assert.Equal(t, false, item["judged_by_gate"])
			}
		}
	})

	t.Run("baseline-31 a run accepts only what a rule of the gate looked at, and what was fixed leaves", func(t *testing.T) {
		violating := func(pkg string) string {
			return fmt.Sprintf(`{"subtype":"architecture","source":"archtest","collected_at":"2026-01-01T00:00:00Z","architecture":{"violations":[{"rule":"no-infra","source_pkg":%q,"target_pkg":"infra","message":"m"}]}}`, pkg)
		}
		evidenceOf := func(finding, violation string) []string {
			return []string{gprFindings("warning", finding), violating(violation), coverageEvidence(90, 100)}
		}
		architectureRule := `{"subtype":"architecture","strategy":{"type":"max_violations","max_violations":{"max":5}}}`
		scenes := map[string]struct {
			rules             []string
			acceptsFindings   bool
			acceptsViolations bool
		}{
			"no gate":                                   {nil, false, false},
			"a gate with only coverage":                 {[]string{gprCoverageRule(0)}, false, false},
			"a gate with only findings":                 {[]string{gprSeverityRule(5, 5, 5)}, true, false},
			"a gate with only the rule of architecture": {[]string{architectureRule}, false, true},
			"a gate with both rules":                    {[]string{gprSeverityRule(5, 5, 5), architectureRule}, true, true},
		}
		for name, scene := range scenes {
			key := "baseline31-" + strings.ReplaceAll(name, " ", "-")
			id := ppProject(t, s, key, scene.rules...)
			baseline := func() (findings, violations int) {
				held := gprRead(t, administrator, "/projects/"+key+"/baseline")
				return len(held["fingerprints"].([]any)), len(held["architecture_ids"].([]any))
			}

			_, first := gprRecord(t, administrator, id, gprRunRequest{commit: "m1", evidence: evidenceOf("f-old", "v-old")})
			findingsAfterFirst, violationsAfterFirst := baseline()
			_, second := gprRecord(t, administrator, id, gprRunRequest{commit: "m2", evidence: evidenceOf("f-new", "v-new")})
			findingsAfterSecond, violationsAfterSecond := baseline()
			_, third := gprRecord(t, administrator, id, gprRunRequest{commit: "m3", evidence: evidenceOf("f-new", "v-new")})

			assert.Equal(t, "pass", gprOutcome(first), name)
			assert.Equal(t, 1, findingsAfterFirst, "%s: the first run saves what it saw", name)
			assert.Equal(t, 1, violationsAfterFirst, "%s: the first run saves what it saw", name)
			assert.Equal(t, "pass", gprOutcome(second), name)
			newInSecond, _ := ppCounters(second)
			assert.EqualValues(t, 1, newInSecond, "%s: the finding of the second run is new", name)
			acceptedFindings, acceptedViolations := 0, 0
			if scene.acceptsFindings {
				acceptedFindings = 1
			}
			if scene.acceptsViolations {
				acceptedViolations = 1
			}
			assert.Equal(t, acceptedFindings, findingsAfterSecond, "%s: what was fixed left, the new finding stays in only when a rule looked at the findings", name)
			assert.Equal(t, acceptedViolations, violationsAfterSecond, "%s: what was fixed left, the new violation stays in only when a rule looked at architecture", name)
			newInThird, existingInThird := ppCounters(third)
			assert.EqualValues(t, 1-acceptedFindings, newInThird, "%s: the next run says if it is still new", name)
			assert.EqualValues(t, acceptedFindings, existingInThird, name)
		}
	})

	t.Run("project-page-04", func(t *testing.T) {
		coverageOnly := ppProject(t, s, "pp04-cov", gprCoverageRule(80))
		measured := ppProject(t, s, "pp04-find", gprCoverageRule(80))
		gprRecord(t, administrator, measured, gprRunRequest{commit: "m1", evidence: []string{gprFindings("note", "n04"), coverageEvidence(90, 100)}})
		require.EqualValues(t, 1, ppField(t, administrator, "pp04-find", "total_findings"), "when somebody looks, the number is there")

		gprRecord(t, administrator, coverageOnly, gprRunRequest{commit: "m1", evidence: []string{coverageEvidence(90, 100)}})

		project := gprRead(t, administrator, "/projects/pp04-cov")
		assert.Contains(t, project, "total_findings")
		assert.Nil(t, project["total_findings"])
		assert.Contains(t, project, "severity_counts")
		assert.Nil(t, project["severity_counts"])
	})

	t.Run("project-page-05", func(t *testing.T) {
		id := ppProject(t, s, "pp05", strict...)
		gprRecord(t, administrator, id, gprRunRequest{commit: "m1", evidence: []string{gprFindings("warning", "w05"), coverageEvidence(90, 100)}})
		require.NotContains(t, gprRead(t, administrator, "/projects/pp05"), "analysed_branch", "before the change the verdict is about the default branch")

		administrator.expect(t, http.StatusNoContent, apiRequest{http.MethodPut, "/projects/pp05/default-branch", `{"default_branch":"develop"}`})

		project := gprRead(t, administrator, "/projects/pp05")
		assert.Equal(t, "develop", project["default_branch"])
		assert.Equal(t, "main", project["analysed_branch"])
		assert.Equal(t, "pass", project["latest_verdict"])
		gprRecord(t, administrator, id, gprRunRequest{commit: "d1", branch: "develop", evidence: []string{gprFindings("error", "e05"), coverageEvidence(90, 100)}})
		after := gprRead(t, administrator, "/projects/pp05")
		assert.NotContains(t, after, "analysed_branch", "the new branch has a run")
		assert.Equal(t, "fail", after["latest_verdict"])
	})

	t.Run("project-page-06", func(t *testing.T) {
		id := ppProject(t, s, "pp06", strict...)
		gprRecord(t, administrator, id, gprRunRequest{commit: "m1", evidence: []string{gprFindings("warning", "w06"), coverageEvidence(90, 100)}})

		_, absolute := gprRecord(t, administrator, id, gprRunRequest{commit: "m2", absolute: true, evidence: []string{gprFindings("error", "e06a", "e06b"), coverageEvidence(50, 100)}})

		require.Equal(t, "fail", gprOutcome(absolute), "the absolute run does fail")
		project := gprRead(t, administrator, "/projects/pp06")
		assert.Equal(t, "pass", project["latest_verdict"])
		assert.EqualValues(t, 1, project["total_findings"])
	})

	t.Run("project-page-07", func(t *testing.T) {
		ppProject(t, s, "pp07", strict...)
		before := ppRules(t, administrator, "pp07")
		require.Contains(t, before, "min_percentage")
		replacement := apiRequest{http.MethodPut, "/projects/pp07/quality-gate", gprGate(gprCoverageRule(10))}
		callers := map[string]caller{"viewer": viewer, "maintainer": maintainer, "project_sync": syncing, "ingest+project_sync": ingestAndSync}

		for who, c := range callers {
			status, body := c.send(t, replacement)
			assert.Equal(t, http.StatusForbidden, status, "%s: %s", who, body)
		}

		assert.Equal(t, before, ppRules(t, administrator, "pp07"))
		administrator.expect(t, http.StatusNoContent, replacement)
		assert.NotEqual(t, before, ppRules(t, administrator, "pp07"), "an administrator can")
	})

	t.Run("project-page-08", func(t *testing.T) {
		ppProject(t, s, "pp08", strict...)
		before := ppRules(t, administrator, "pp08")
		require.Contains(t, before, "min_percentage")

		status, body := syncing.send(t, apiRequest{http.MethodPost, "/projects/pp08/quality-gate", gprGate(gprCoverageRule(1))})

		assert.Equal(t, http.StatusConflict, status, string(body))
		assert.Equal(t, before, ppRules(t, administrator, "pp08"))
	})

	t.Run("project-page-10", func(t *testing.T) {
		ppProject(t, s, "pp10", strict...)
		before := ppRules(t, administrator, "pp10")
		require.Contains(t, before, "count_by_severity")

		for _, body := range []string{`{}`, `{"rules":null}`} {
			status, answer := administrator.send(t, apiRequest{http.MethodPut, "/projects/pp10/quality-gate", body})
			assert.Equal(t, http.StatusBadRequest, status, "%s: %s", body, answer)
		}

		assert.Equal(t, before, ppRules(t, administrator, "pp10"))
		administrator.expect(t, http.StatusNoContent, apiRequest{http.MethodPut, "/projects/pp10/quality-gate", `{"rules":[]}`})
		assert.Equal(t, "[]", ppRules(t, administrator, "pp10"), "an explicit empty list is the way to remove the gate")
	})

	t.Run("project-page-11", func(t *testing.T) {
		ppProject(t, s, "pp11", strict...)
		before := ppRules(t, administrator, "pp11")
		withoutMin := `{"rules":[{"subtype":"coverage","strategy":{"type":"min_percentage","min_percentage":{}}}]}`

		status, body := administrator.send(t, apiRequest{http.MethodPut, "/projects/pp11/quality-gate", withoutMin})

		assert.Equal(t, http.StatusBadRequest, status, string(body))
		text := gprProblemText(t, body)
		assert.Contains(t, text, "coverage")
		assert.Contains(t, text, "min")
		assert.Equal(t, before, ppRules(t, administrator, "pp11"))
		administrator.expect(t, http.StatusNoContent, apiRequest{http.MethodPut, "/projects/pp11/quality-gate", gprGate(gprCoverageRule(0))})
		assert.Contains(t, ppRules(t, administrator, "pp11"), `"min":0`, "a minimum that is sent as 0 is kept as 0")
	})

	t.Run("project-page-12", func(t *testing.T) {
		ppProject(t, s, "pp12")
		resolving := `{"subtype":"code_quality","strategy":{"type":"count_by_severity","count_by_severity":{"max_error":0,"max_warning":5,"max_note":0}},"min_resolved":1}`
		trending := `{"subtype":"coverage","strategy":{"type":"min_percentage","min_percentage":{"min":80}},"min_delta":0}`

		administrator.expect(t, http.StatusNoContent, apiRequest{http.MethodPut, "/projects/pp12/quality-gate", gprGate(resolving, trending)})

		rules := ppField(t, administrator, "pp12", "quality_gate_rules").([]any)
		require.Len(t, rules, 2)
		bySubtype := map[string]map[string]any{}
		for _, rule := range rules {
			bySubtype[rule.(map[string]any)["subtype"].(string)] = rule.(map[string]any)
		}
		assert.EqualValues(t, 1, bySubtype["code_quality"]["min_resolved"])
		require.Contains(t, bySubtype["coverage"], "min_delta")
		assert.EqualValues(t, 0, bySubtype["coverage"]["min_delta"])
	})

	t.Run("project-page-13", func(t *testing.T) {
		ppProject(t, s, "pp13")
		request := apiRequest{http.MethodPut, "/projects/pp13/default-branch", `{"default_branch":"trunk"}`}
		require.Equal(t, "main", ppField(t, administrator, "pp13", "default_branch"))

		for who, c := range notAdministrators {
			status, body := c.send(t, request)
			assert.Equal(t, http.StatusForbidden, status, "%s: %s", who, body)
		}

		assert.Equal(t, "main", ppField(t, administrator, "pp13", "default_branch"))
		administrator.expect(t, http.StatusNoContent, request)
		assert.Equal(t, "trunk", ppField(t, administrator, "pp13", "default_branch"), "an administrator can")
	})

	t.Run("project-page-14", func(t *testing.T) {
		ppProject(t, s, "pp14")
		request := apiRequest{http.MethodPut, "/projects/pp14/default-branch", `{"default_branch":"trunk"}`}

		for who, c := range map[string]caller{"project_sync": syncing, "ingest+project_sync": ingestAndSync} {
			status, body := c.send(t, request)
			assert.Equal(t, http.StatusForbidden, status, "%s: %s", who, body)
		}

		assert.Equal(t, "main", ppField(t, administrator, "pp14", "default_branch"))
		administrator.expect(t, http.StatusNoContent, request)
	})

	t.Run("project-page-15", func(t *testing.T) {
		id := ppProject(t, s, "pp15", gprSeverityRule(0, 20, 0))
		accepted := gprFindings("warning", ppFiles(10, "w15")...)
		_, first := gprRecord(t, administrator, id, gprRunRequest{commit: "m1", evidence: []string{accepted}})
		newFirst, _ := ppCounters(first)
		require.EqualValues(t, 10, newFirst, "at first the ten are new")
		_, second := gprRecord(t, administrator, id, gprRunRequest{commit: "m2", evidence: []string{accepted}})
		newSecond, existingSecond := ppCounters(second)
		require.EqualValues(t, 0, newSecond)
		require.EqualValues(t, 10, existingSecond, "on main the ten are accepted")

		administrator.expect(t, http.StatusNoContent, apiRequest{http.MethodPut, "/projects/pp15/default-branch", `{"default_branch":"develop"}`})
		_, onDevelop := gprRecord(t, administrator, id, gprRunRequest{commit: "d1", branch: "develop", evidence: []string{accepted}})

		newFindings, existing := ppCounters(onDevelop)
		assert.EqualValues(t, 0, newFindings)
		assert.EqualValues(t, 10, existing)
		_, withOneMore := gprRecord(t, administrator, id, gprRunRequest{commit: "d2", branch: "develop", evidence: []string{gprFindings("warning", append(ppFiles(10, "w15"), "w15-extra")...)}})
		newWithOne, _ := ppCounters(withOneMore)
		assert.EqualValues(t, 1, newWithOne, "a finding that is really new still counts")
	})

	t.Run("project-page-16", func(t *testing.T) {
		ppProject(t, s, "pp16")
		administrator.expect(t, http.StatusNoContent, apiRequest{http.MethodPut, "/projects/pp16/languages", `{"languages":["go"]}`})
		request := apiRequest{http.MethodPut, "/projects/pp16/languages", `{"languages":["rust"]}`}

		for who, c := range notAdministrators {
			status, body := c.send(t, request)
			assert.Equal(t, http.StatusForbidden, status, "%s: %s", who, body)
		}

		assert.Equal(t, []any{"go"}, ppField(t, administrator, "pp16", "languages"))
		administrator.expect(t, http.StatusNoContent, request)
		assert.Equal(t, []any{"rust"}, ppField(t, administrator, "pp16", "languages"), "an administrator can")
	})

	t.Run("project-page-17", func(t *testing.T) {
		viewerPerson := s.newPerson(t, "viewer")
		viewerSession := s.asSession(viewerPerson.Session)
		viewerToken := s.asToken(s.mint(t, viewerSession, []string{"read"}, 0).Token)
		before := len(gprItems(t, administrator, "/projects"))
		request := func(key string) apiRequest {
			return apiRequest{http.MethodPost, "/projects", fmt.Sprintf(`{"key":%q,"name":"x","target_pattern":"//..."}`, key)}
		}

		for who, c := range map[string]caller{"session": viewerSession, "token": viewerToken} {
			status, body := c.send(t, request("pp17-"+who))
			assert.Equal(t, http.StatusForbidden, status, "%s: %s", who, body)
		}

		assert.Equal(t, before, len(gprItems(t, administrator, "/projects")))
		administrator.expect(t, http.StatusCreated, request("pp17-administrator"))
		assert.Equal(t, before+1, len(gprItems(t, administrator, "/projects")), "an administrator can")
	})

	t.Run("project-page-18", func(t *testing.T) {
		other := gprOtherOrganization(t, s, "project-other")
		gprProjectAs(t, other, "pp18-secret")
		require.Equal(t, "pp18-secret", gprRead(t, other, "/projects/pp18-secret")["key"], "the other organization has it")

		status, body := administrator.send(t, get("/projects/pp18-secret"))
		missingStatus, missing := administrator.send(t, get("/projects/pp18-made-up"))

		assert.Equal(t, http.StatusNotFound, status, string(body))
		assert.Equal(t, http.StatusNotFound, missingStatus)
		assert.Equal(t, gprProblemText(t, missing), gprProblemText(t, body))
		assert.NotContains(t, string(body), "pp18-secret")
	})

	t.Run("project-page-19", func(t *testing.T) {
		adminToken := s.mint(t, administrator, []string{"admin", "project_sync"}, 0).Token
		api := sender{api: s.api, token: adminToken}
		gate := func(maxError int) string { return gprGate(gprSeverityRule(maxError, 5, 0)) }
		gatePut := func(key string, maxError int) apiRequest {
			return apiRequest{http.MethodPut, "/projects/" + key + "/quality-gate", gate(maxError)}
		}
		storedMaxError := func(key string) int {
			rules := gprRead(t, administrator, "/projects/"+key)["quality_gate_rules"].([]any)
			require.Len(t, rules, 1)
			counts := rules[0].(map[string]any)["strategy"].(map[string]any)["count_by_severity"].(map[string]any)
			return int(counts["max_error"].(float64))
		}
		type answer struct {
			status int
			body   string
		}
		overlapped := func(t *testing.T, id string, requests ...apiRequest) []answer {
			t.Helper()
			ctx := context.Background()
			hold, err := s.db.BeginTx(ctx, nil)
			require.NoError(t, err)
			released := false
			defer func() {
				if !released {
					_ = hold.Rollback()
				}
			}()
			_, err = hold.ExecContext(ctx, "SELECT 1 FROM projects WHERE id = ? FOR UPDATE", id)
			require.NoError(t, err)

			answers := make([]answer, len(requests))
			errs := make([]error, len(requests))
			var running sync.WaitGroup
			for position, request := range requests {
				running.Add(1)
				go func() {
					defer running.Done()
					status, body, err := api.call(request.method, request.path, request.body)
					answers[position], errs[position] = answer{status, string(body)}, err
				}()
			}
			require.Eventually(t, func() bool {
				var waiting int
				row := s.db.QueryRowContext(ctx, "SELECT count(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock' AND query LIKE '%UPDATE projects%' AND query NOT LIKE '%pg_stat_activity%'")
				return row.Scan(&waiting) == nil && waiting == len(requests)
			}, srvLimit, 10*time.Millisecond, "every request has read the project and waits to write it")
			require.NoError(t, hold.Commit())
			released = true
			running.Wait()
			for _, err := range errs {
				require.NoError(t, err)
			}
			return answers
		}
		counted := func(answers []answer) (written, refused []int) {
			for position, each := range answers {
				switch each.status {
				case http.StatusNoContent, http.StatusCreated:
					written = append(written, position)
				case http.StatusConflict:
					refused = append(refused, position)
				}
			}
			return written, refused
		}

		for round := 0; round < 5; round++ {
			key := fmt.Sprintf("pp19-gate-%d", round)
			id := ppProject(t, s, key)
			answers := overlapped(t, id, gatePut(key, 1), gatePut(key, 2))

			written, refused := counted(answers)
			require.Len(t, written, 1, "round %d: %+v", round, answers)
			require.Len(t, refused, 1, "round %d: %+v", round, answers)
			assert.Equal(t, written[0]+1, storedMaxError(key), "round %d: what is stored is what the 204 said", round)
			assert.Contains(t, answers[refused[0]].body, "changed by another request", "round %d", round)
		}

		sameKey := "pp19-same"
		same := overlapped(t, ppProject(t, s, sameKey), gatePut(sameKey, 3), gatePut(sameKey, 3))
		for _, each := range same {
			assert.Equal(t, http.StatusNoContent, each.status, "the other request left exactly what this one asks: %+v", same)
		}
		assert.Equal(t, 3, storedMaxError(sameKey))

		partsKey := "pp19-parts"
		parts := overlapped(t, ppProject(t, s, partsKey),
			gatePut(partsKey, 4),
			apiRequest{http.MethodPut, "/projects/" + partsKey + "/languages", `{"languages":["go"]}`},
			apiRequest{http.MethodPut, "/projects/" + partsKey + "/default-branch", `{"default_branch":"develop"}`})
		for _, each := range parts {
			assert.Equal(t, http.StatusNoContent, each.status, "changes of different parts are all kept: %+v", parts)
		}
		assert.Equal(t, 4, storedMaxError(partsKey))
		assert.Equal(t, []any{"go"}, ppField(t, administrator, partsKey, "languages"))
		assert.Equal(t, "develop", ppField(t, administrator, partsKey, "default_branch"))

		for _, part := range []struct{ path, first, second, field string }{
			{"languages", `{"languages":["go"]}`, `{"languages":["rust"]}`, "languages"},
			{"default-branch", `{"default_branch":"develop"}`, `{"default_branch":"trunk"}`, "default_branch"},
		} {
			key := "pp19-" + part.path
			answers := overlapped(t, ppProject(t, s, key),
				apiRequest{http.MethodPut, "/projects/" + key + "/" + part.path, part.first},
				apiRequest{http.MethodPut, "/projects/" + key + "/" + part.path, part.second})
			written, refused := counted(answers)
			require.Len(t, written, 1, "%s: %+v", part.path, answers)
			require.Len(t, refused, 1, "%s: %+v", part.path, answers)
			assert.Contains(t, answers[refused[0]].body, "changed by another request", part.path)
		}

		adoptKey := "pp19-adopt"
		adoptID := ppProject(t, s, adoptKey)
		adopted := overlapped(t, adoptID,
			apiRequest{http.MethodPost, "/projects/" + adoptKey + "/quality-gate", gate(5)},
			apiRequest{http.MethodPost, "/projects/" + adoptKey + "/quality-gate", gate(6)})
		written, refused := counted(adopted)
		assert.Len(t, written, 1, "%+v", adopted)
		assert.Len(t, refused, 1, "%+v", adopted)
		assert.Equal(t, 5+written[0], storedMaxError(adoptKey))

		sequentialKey := "pp19-sequential"
		ppProject(t, s, sequentialKey)
		administrator.expect(t, http.StatusNoContent, gatePut(sequentialKey, 7))
		administrator.expect(t, http.StatusNoContent, gatePut(sequentialKey, 8))
		assert.Equal(t, 8, storedMaxError(sequentialKey), "one after the other, both change the gate")
	})

	t.Run("project-page-20", func(t *testing.T) {
		id := ppProject(t, s, "pp20")
		old, _ := gprRecord(t, administrator, id, gprRunRequest{commit: "m1", evidence: []string{gprFindings("error", "e20")}})
		require.Equal(t, false, gprRead(t, administrator, "/casefiles/"+old)["judged_by_gate"])

		gprSetGate(t, s, "pp20", gprSeverityRule(0, 0, 0))

		assert.Equal(t, false, gprRead(t, administrator, "/casefiles/"+old)["judged_by_gate"], "the run that was judged without a gate still says so")
		_, later := gprRecord(t, administrator, id, gprRunRequest{commit: "m2", evidence: []string{gprFindings("error", "e20-new")}})
		assert.Equal(t, "fail", gprOutcome(later), "a new run is judged by the new gate")
	})

	t.Run("project-page-23", func(t *testing.T) {
		ppProject(t, s, "pp23")
		hidden := "dev\u200belop"
		body, err := json.Marshal(map[string]string{"default_branch": hidden})
		require.NoError(t, err)

		status, answer := administrator.send(t, apiRequest{http.MethodPut, "/projects/pp23/default-branch", string(body)})

		assert.Equal(t, http.StatusBadRequest, status, string(answer))
		assert.Contains(t, strings.ToUpper(gprProblemText(t, answer)), "U+200B")
		assert.Equal(t, "main", ppField(t, administrator, "pp23", "default_branch"))
		assert.Equal(t, http.StatusOK, administrator.status(t, get("/projects")), "the list of projects still opens")
		administrator.expect(t, http.StatusNoContent, apiRequest{http.MethodPut, "/projects/pp23/default-branch", `{"default_branch":"develop"}`})
	})

	t.Run("project-page-24 and project-page-25", func(t *testing.T) {
		ppProject(t, s, "pp24")
		administrator.expect(t, http.StatusNoContent, apiRequest{http.MethodPut, "/projects/pp24/languages", `{"languages":["go","python"]}`})
		require.ElementsMatch(t, []any{"go", "python"}, ppField(t, administrator, "pp24", "languages"))

		status, body := administrator.send(t, apiRequest{http.MethodPut, "/projects/pp24/languages", `{}`})

		assert.Equal(t, http.StatusBadRequest, status, string(body))
		assert.ElementsMatch(t, []any{"go", "python"}, ppField(t, administrator, "pp24", "languages"))

		administrator.expect(t, http.StatusNoContent, apiRequest{http.MethodPut, "/projects/pp24/languages", `{"languages":[]}`})
		assert.Empty(t, ppField(t, administrator, "pp24", "languages"))
	})

	t.Run("project-page-26", func(t *testing.T) {
		administrator.expect(t, http.StatusCreated, apiRequest{http.MethodPost, "/projects", `{"key":"pp26","name":"First name","target_pattern":"//..."}`})

		status, body := administrator.send(t, apiRequest{http.MethodPost, "/projects", `{"key":"pp26","name":"Second name","target_pattern":"//..."}`})

		assert.Equal(t, http.StatusConflict, status, string(body))
		assert.Equal(t, "First name", ppField(t, administrator, "pp26", "name"))
	})

	t.Run("project-page-27", func(t *testing.T) {
		ppProject(t, s, "pp27")
		before := gprRead(t, administrator, "/projects/pp27")
		require.Equal(t, false, before["quality_gate_decided"])
		require.Empty(t, before["quality_gate_rules"])

		syncing.expect(t, http.StatusCreated, apiRequest{http.MethodPost, "/projects/pp27/quality-gate", gprGate(gprCoverageRule(70))})

		after := gprRead(t, administrator, "/projects/pp27")
		assert.Equal(t, true, after["quality_gate_decided"])
		require.Len(t, after["quality_gate_rules"], 1)
		assert.Equal(t, "coverage", after["quality_gate_rules"].([]any)[0].(map[string]any)["subtype"])
	})

	t.Run("project-page-28", func(t *testing.T) {
		ppProject(t, s, "pp28")

		answer := ingesting.expect(t, http.StatusOK, get("/projects/pp28"))

		assert.Equal(t, "pp28", gprDecode(t, answer)["key"])
		assert.Equal(t, http.StatusForbidden, syncing.status(t, get("/projects/pp28")), "a token with another scope cannot")
	})

	t.Run("project-page-09", func(t *testing.T) {
		workspace := copiedExample(t)
		declaration := filepath.Join(workspace, ".gavel", "gavel.yaml")
		appendToFile(t, declaration, `    - name: api-gateway-control
      pattern: //internal/...
      tooling:
        go: [golangci-lint, archtest]
      quality_gate:
        findings:
            max_error: 0
        coverage:
            min: 90
        architecture_violations:
            max: 0
`)
		token := s.mint(t, administrator, []string{"ingest", "project_sync", "read"}, 0).Token
		reader := s.asToken(token)
		gprProject(t, s, "api-gateway")
		administrator.expect(t, http.StatusNoContent, apiRequest{http.MethodPut, "/projects/api-gateway/quality-gate", `{"rules":[]}`})
		judge := func(project, commit string) {
			stdout, stderr, exitCode := runGavel(t, workspace, "judge", "--project="+project, "--branch=main", "--commit="+commit, "--server="+s.url, "--token="+token)
			require.True(t, exitCode == 0 || exitCode == 1, "stdout: %s\nstderr: %s", stdout, stderr)
			require.NotContains(t, stderr, "server submission failed")
		}

		judge("api-gateway-control", "gate-one")
		judge("api-gateway", "gate-one")
		judge("api-gateway", "gate-two")

		control := gprRead(t, reader, "/projects/api-gateway-control")
		assert.Equal(t, true, control["quality_gate_decided"])
		assert.NotEmpty(t, control["quality_gate_rules"], "a run does give its rules to a project nobody decided")
		emptied := gprRead(t, reader, "/projects/api-gateway")
		assert.Equal(t, true, emptied["quality_gate_decided"])
		assert.Empty(t, emptied["quality_gate_rules"], "the emptied gate stays empty")
		assert.Equal(t, false, emptied["judged_by_gate"])
		assert.Len(t, gprItems(t, reader, "/projects/api-gateway/casefiles"), 2)
	})
}
