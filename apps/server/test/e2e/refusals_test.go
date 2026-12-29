//go:build e2e

package e2e_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const unknownID = "00000000-0000-0000-0000-000000000001"

const notOneOfTheCursors = "the cursor is not one this list gave: send the next_cursor of the previous page exactly as it came"

func TestServer_WhatCannotBeAnsweredIsRefusedWithItsStatusAndItsReason(t *testing.T) {
	srv := startRealServer(t)
	session := adminSession(t, srv.URL)
	token := createToken(t, srv.URL, session, `["ingest","project_sync"]`)
	project := createProject(t, srv.URL, session, "known")
	runID, err := sender{api: srv.URL + "/api/v1", token: token}.open(project.ID, "abc123", "")
	require.NoError(t, err)

	evidence := func(subtype, extra string) string {
		return fmt.Sprintf(`{"subtype":%q,"source":"s","collected_at":"2026-01-01T00:00:00Z"%s}`, subtype, extra)
	}
	pullRequest := func(number string) string {
		return fmt.Sprintf(`{"number":%s,"title":"t","petitioner":"a","source_branch":"f","target_branch":"main","commit_sha":"abc123","run_branch":"main"}`, number)
	}
	const coverage = `"coverage":{"covered_lines":1,"total_lines":2,"by_language":[]}`
	const exactlyOne = "an evidence has exactly one content, that of its subtype"

	refused := []struct {
		name   string
		method string
		path   string
		body   string
		status int
		reason string
	}{
		{"code_quality without findings", "POST", "/casefiles/" + runID + "/evidence", evidence("code_quality", ""), 400, "code_quality subtype requires findings payload (an empty list is valid)"},
		{"sast without findings", "POST", "/casefiles/" + runID + "/evidence", evidence("sast", ""), 400, "sast subtype requires findings payload (an empty list is valid)"},
		{"coverage without coverage", "POST", "/casefiles/" + runID + "/evidence", evidence("coverage", ""), 400, "coverage subtype requires coverage payload"},
		{"new_code_coverage without its content", "POST", "/casefiles/" + runID + "/evidence", evidence("new_code_coverage", ""), 400, "new_code_coverage subtype requires new_code_coverage payload"},
		{"license without license", "POST", "/casefiles/" + runID + "/evidence", evidence("license", ""), 400, "license subtype requires license payload"},
		{"architecture without architecture", "POST", "/casefiles/" + runID + "/evidence", evidence("architecture", ""), 400, "architecture subtype requires architecture payload"},
		{"tool_execution without tool_execution", "POST", "/casefiles/" + runID + "/evidence", evidence("tool_execution", ""), 400, "tool_execution subtype requires tool_execution payload"},
		{"coverage with findings too", "POST", "/casefiles/" + runID + "/evidence", evidence("coverage", ","+coverage+`,"findings":[]`), 400, exactlyOne + "; got findings, coverage"},
		{"findings with a license too", "POST", "/casefiles/" + runID + "/evidence", evidence("code_quality", `,"findings":[],"license":{"dependencies":[]}`), 400, exactlyOne + "; got findings, license"},

		{"cursor of the projects", "GET", "/projects?cursor=zzz", "", 400, notOneOfTheCursors},
		{"cursor of the runs", "GET", "/casefiles?project_id=" + project.ID + "&cursor=zzz", "", 400, notOneOfTheCursors},
		{"cursor of the runs of a project", "GET", "/projects/known/casefiles?cursor=zzz", "", 400, notOneOfTheCursors},
		{"cursor of the findings", "GET", "/findings?cursor=zzz", "", 400, notOneOfTheCursors},
		{"cursor of the pull requests", "GET", "/pleadings?cursor=zzz", "", 400, notOneOfTheCursors},
		{"cursor of the pull requests of a project", "GET", "/projects/known/pleadings?cursor=zzz", "", 400, notOneOfTheCursors},
		{"cursor of the gavelspaces", "GET", "/gavelspaces?cursor=zzz", "", 400, notOneOfTheCursors},

		{"pull request number past the biggest", "POST", "/projects/known/pleadings", pullRequest("2147483648"), 400, "number must be a whole number from -2147483648 to 2147483647"},
		{"pull request number far past the biggest", "POST", "/projects/known/pleadings", pullRequest("9999999999999999999"), 400, "number must be a whole number from -2147483648 to 2147483647"},
		{"pull request number with a fraction", "POST", "/projects/known/pleadings", pullRequest("1.5"), 400, "number must be a whole number"},
		{"pull request number zero", "POST", "/projects/known/pleadings", pullRequest("0"), 400, "number must be from 1 to 2147483647, got 0"},
		{"pull request number below zero", "POST", "/projects/known/pleadings", pullRequest("-1"), 400, "number must be from 1 to 2147483647, got -1"},

		{"a project that does not exist", "GET", "/projects/nothing", "", 404, "project not found"},
		{"the baseline of a project that does not exist", "GET", "/projects/nothing/baseline", "", 404, "project not found"},
		{"the runs of a project that does not exist", "GET", "/projects/nothing/casefiles", "", 404, "project not found"},
		{"a pull request of a project that does not exist", "POST", "/projects/nothing/pleadings", pullRequest("1"), 404, "project not found"},
		{"a run opened on a project that does not exist", "POST", "/casefiles", `{"project_id":"` + unknownID + `","commit_sha":"x","branch":"main"}`, 404, "project not found"},
		{"the runs of an id that is no project", "GET", "/casefiles?project_id=" + unknownID, "", 404, "project not found"},
		{"the findings of an id that is no project", "GET", "/findings?project_id=" + unknownID, "", 404, "project not found"},
		{"a run that does not exist", "GET", "/casefiles/" + unknownID, "", 404, "case file not found"},
		{"evidence for a run that does not exist", "POST", "/casefiles/" + unknownID + "/evidence", evidence("coverage", ","+coverage), 404, "case file not found"},
		{"the end of a run that does not exist", "POST", "/casefiles/" + unknownID + "/finalize", `{"tests":"passed"}`, 404, "case file not found"},
		{"the findings of a run that does not exist", "GET", "/findings?casefile_id=" + unknownID, "", 404, "case file not found"},
		{"a pull request that does not exist", "GET", "/pleadings/" + unknownID, "", 404, "pleading not found"},
		{"a gavelspace that does not exist", "GET", "/gavelspaces/nothing", "", 404, "gavelspace not found"},
		{"the runs of a gavelspace that does not exist", "GET", "/casefiles?gavelspace=nothing", "", 404, "gavelspace not found"},

		{"a run id that is not an id", "GET", "/casefiles/not-an-id", "", 400, "id must be an id"},
		{"a project id that is not an id", "GET", "/findings?project_id=not-an-id", "", 400, "project_id must be an id"},
	}
	for _, refusal := range refused {
		t.Run(refusal.name, func(t *testing.T) {
			status, body := sendJSON(t, refusal.method, srv.URL+"/api/v1"+refusal.path, refusal.body, session, "")

			assert.Equal(t, refusal.status, status, string(body))
			assert.True(t, strings.Contains(string(body), refusal.reason), "the reason %q must be in: %s", refusal.reason, body)
		})
	}

	t.Run("a run that was refused stays open and empty", func(t *testing.T) {
		var run struct {
			Evidences []any `json:"evidences"`
		}
		answerOf(t, srv.URL+"/api/v1/casefiles/"+runID, session, "", &run)
		assert.Empty(t, run.Evidences)
	})
}
