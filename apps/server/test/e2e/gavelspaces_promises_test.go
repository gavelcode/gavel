//go:build e2e

package e2e_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const otherOrganizationPassword = "other-organization-pass-1!"

func gprStart(t *testing.T) *tokensServer {
	t.Helper()
	s := startTokensServer(t)
	s.admin = adminSession(t, s.url)
	return s
}

func gprBody(t *testing.T, values map[string]any) string {
	t.Helper()
	encoded, err := json.Marshal(values)
	require.NoError(t, err)
	return string(encoded)
}

func gprDecode(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var decoded map[string]any
	require.NoError(t, json.Unmarshal(body, &decoded), string(body))
	return decoded
}

func gprRead(t *testing.T, c caller, path string) map[string]any {
	t.Helper()
	return gprDecode(t, c.expect(t, http.StatusOK, get(path)))
}

func gprItems(t *testing.T, c caller, path string) []map[string]any {
	t.Helper()
	var all []map[string]any
	cursor := ""
	for {
		separator := "?"
		if strings.Contains(path, "?") {
			separator = "&"
		}
		page := gprRead(t, c, path+separator+"limit=200"+cursor)
		for _, item := range page["items"].([]any) {
			all = append(all, item.(map[string]any))
		}
		next, _ := page["next_cursor"].(string)
		if next == "" {
			return all
		}
		cursor = "&cursor=" + url.QueryEscape(next)
	}
}

func gprNames(t *testing.T, c caller) []string {
	t.Helper()
	var names []string
	for _, item := range gprItems(t, c, "/gavelspaces") {
		names = append(names, item["name"].(string))
	}
	return names
}

func gprMembers(t *testing.T, c caller, name string) (int, []string) {
	t.Helper()
	status, body := c.send(t, get("/gavelspaces/"+url.PathEscape(name)))
	if status != http.StatusOK {
		return status, nil
	}
	var keys []string
	for _, project := range gprDecode(t, body)["projects"].([]any) {
		keys = append(keys, project.(map[string]any)["key"].(string))
	}
	return status, keys
}

func gprMembersOK(t *testing.T, c caller, name string) []string {
	t.Helper()
	status, keys := gprMembers(t, c, name)
	require.Equal(t, http.StatusOK, status, name)
	return keys
}

func gprProject(t *testing.T, s *tokensServer, key string) string {
	t.Helper()
	return createProject(t, s.url, s.admin, key).ID
}

func gprDeclare(name string, keys ...string) apiRequest {
	quoted, _ := json.Marshal(keys)
	return apiRequest{http.MethodPost, "/gavelspaces/" + url.PathEscape(name) + "/declaration", `{"project_keys":` + string(quoted) + `}`}
}

func gprCreate(name string) apiRequest {
	quoted, _ := json.Marshal(name)
	return apiRequest{http.MethodPost, "/gavelspaces", `{"name":` + string(quoted) + `}`}
}

func gprAdd(name, projectID string) apiRequest {
	return apiRequest{http.MethodPost, "/gavelspaces/" + url.PathEscape(name) + "/projects", fmt.Sprintf(`{"project_id":%q}`, projectID)}
}

func gprTakeOut(name, projectID string) apiRequest {
	return apiRequest{method: http.MethodDelete, path: "/gavelspaces/" + url.PathEscape(name) + "/projects/" + projectID}
}

func gprDrop(name string) apiRequest {
	return apiRequest{method: http.MethodDelete, path: "/gavelspaces/" + url.PathEscape(name)}
}

func gprProblemText(t *testing.T, body []byte) string {
	t.Helper()
	problem := gprDecode(t, body)
	return fmt.Sprint(problem["title"], " ", problem["detail"])
}

func gprFindings(severity string, fingerprints ...string) string {
	items := make([]string, 0, len(fingerprints))
	for _, fingerprint := range fingerprints {
		items = append(items, fmt.Sprintf(`{"tool":"t","rule_id":"r","severity":%q,"file_path":"%s.go","line":1,"message":"m %s","fingerprint":%q}`, severity, fingerprint, fingerprint, fingerprint))
	}
	return fmt.Sprintf(`{"subtype":"code_quality","source":"lint","collected_at":"2026-01-01T00:00:00Z","findings":[%s]}`, strings.Join(items, ","))
}

func gprToolFailure(tool, reason string, degraded bool) string {
	return fmt.Sprintf(`{"subtype":"tool_execution","source":"gavel","collected_at":"2026-01-01T00:00:00Z","tool_execution":{"failures":[{"tool":%q,"reason":%q,"degraded":%t}]}}`, tool, reason, degraded)
}

func gprToolsRan() string {
	return `{"subtype":"tool_execution","source":"gavel","collected_at":"2026-01-01T00:00:00Z","tool_execution":{"failures":[]}}`
}

func gprGate(rules ...string) string {
	return `{"rules":[` + strings.Join(rules, ",") + `]}`
}

func gprSeverityRule(maxError, maxWarning, maxNote int) string {
	return fmt.Sprintf(`{"subtype":"code_quality","strategy":{"type":"count_by_severity","count_by_severity":{"max_error":%d,"max_warning":%d,"max_note":%d}}}`, maxError, maxWarning, maxNote)
}

func gprCoverageRule(minimum float64) string {
	return fmt.Sprintf(`{"subtype":"coverage","strategy":{"type":"min_percentage","min_percentage":{"min":%v}}}`, minimum)
}

func gprSetGate(t *testing.T, s *tokensServer, key string, rules ...string) {
	t.Helper()
	s.asSession(s.admin).expect(t, http.StatusNoContent, apiRequest{http.MethodPut, "/projects/" + key + "/quality-gate", gprGate(rules...)})
}

type gprRunRequest struct {
	commit    string
	branch    string
	absolute  bool
	startedAt string
	scope     map[string]any
	evidence  []string
	leaveOpen bool
	tests     string
}

func gprRecord(t *testing.T, c caller, projectID string, r gprRunRequest) (string, map[string]any) {
	t.Helper()
	if r.branch == "" {
		r.branch = "main"
	}
	if r.tests == "" {
		r.tests = "passed"
	}
	open := map[string]any{"project_id": projectID, "commit_sha": r.commit, "branch": r.branch}
	if r.absolute {
		open["fresh_evaluation"] = true
	}
	if r.startedAt != "" {
		open["started_at"] = r.startedAt
	}
	if r.scope != nil {
		open["scope"] = r.scope
	}
	opened := gprDecode(t, c.expect(t, http.StatusCreated, apiRequest{http.MethodPost, "/casefiles", gprBody(t, open)}))
	id := opened["case_file_id"].(string)
	if len(r.evidence) == 0 && !r.leaveOpen {
		r.evidence = []string{gprToolsRan()}
	}
	for _, evidence := range r.evidence {
		c.expect(t, http.StatusCreated, apiRequest{http.MethodPost, "/casefiles/" + id + "/evidence", evidence})
	}
	if r.leaveOpen {
		return id, nil
	}
	finalized := gprDecode(t, c.expect(t, http.StatusOK, apiRequest{http.MethodPost, "/casefiles/" + id + "/finalize", fmt.Sprintf(`{"tests":%q}`, r.tests)}))
	return id, finalized
}

func gprOutcome(finalized map[string]any) string {
	return finalized["verdict"].(map[string]any)["outcome"].(string)
}

func gprProjectAs(t *testing.T, c caller, key string) string {
	t.Helper()
	body := gprBody(t, map[string]any{"key": key, "name": key, "target_pattern": "//..."})
	return gprDecode(t, c.expect(t, http.StatusCreated, apiRequest{http.MethodPost, "/projects", body}))["project_id"].(string)
}

func gprOtherOrganization(t *testing.T, s *tokensServer, slug string) caller {
	t.Helper()
	email := slug + "-owner@other.example"
	command := exec.Command(serverBinary(t), "tenant", "provision", "--slug", slug, "--display-name", slug,
		"--admin-email", email, "--admin-password", otherOrganizationPassword)
	command.Env = []string{"GAVEL_DATABASE_URL=" + s.dsn, "HOME=" + os.Getenv("HOME"), "PATH=" + os.Getenv("PATH")}
	var output bytes.Buffer
	command.Stdout = &output
	command.Stderr = &output
	require.NoError(t, command.Run(), output.String())

	signIn := func(password string) *http.Cookie {
		body := gprBody(t, map[string]any{"tenant": slug, "email": email, "password": password})
		response, err := http.Post(s.api+"/sessions", "application/json", strings.NewReader(body))
		require.NoError(t, err)
		defer response.Body.Close()
		require.Equal(t, http.StatusOK, response.StatusCode)
		for _, cookie := range response.Cookies() {
			if cookie.Name == "gavel_session" {
				return cookie
			}
		}
		t.Fatal("no session cookie")
		return nil
	}
	first := signIn(otherOrganizationPassword)
	changed := "other-organization-new-pass-2!"
	status, answer := sendJSON(t, http.MethodPost, s.api+"/me/password",
		fmt.Sprintf(`{"current_password":%q,"new_password":%q}`, otherOrganizationPassword, changed), first, "")
	require.Equal(t, http.StatusNoContent, status, string(answer))
	return s.asSession(signIn(changed))
}

func gprParallel(t *testing.T, token string, api string, requests ...apiRequest) []int {
	t.Helper()
	statuses := make([]int, len(requests))
	errs := make([]error, len(requests))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, r := range requests {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			status, _, err := sender{api: api, token: token}.call(r.method, r.path, r.body)
			statuses[i], errs[i] = status, err
		}()
	}
	close(start)
	wg.Wait()
	for _, err := range errs {
		require.NoError(t, err)
	}
	return statuses
}

func TestServer_GavelspacesPromises(t *testing.T) {
	s := gprStart(t)
	administrator := s.asSession(s.admin)
	viewer := s.asSession(s.newPerson(t, "viewer").Session)
	maintainer := s.asSession(s.newPerson(t, "maintainer").Session)
	syncToken := s.mint(t, administrator, []string{"project_sync"}, 0).Token
	syncing := s.asToken(syncToken)
	ingestOnly := s.asToken(s.mint(t, administrator, []string{"ingest"}, 0).Token)
	readOnly := s.asToken(s.mint(t, administrator, []string{"read"}, 0).Token)
	other := gprOtherOrganization(t, s, "other-org")
	notAdministrators := map[string]caller{"viewer": viewer, "maintainer": maintainer}

	t.Run("gavelspaces-01", func(t *testing.T) {
		before := gprNames(t, administrator)
		for who, c := range notAdministrators {
			status, body := c.send(t, gprCreate("refused-"+who))
			assert.Equal(t, http.StatusForbidden, status, "%s: %s", who, body)
		}
		assert.Equal(t, before, gprNames(t, administrator), "the list has no new name")

		administrator.expect(t, http.StatusCreated, gprCreate("created-by-administrator"))
		assert.Contains(t, gprNames(t, administrator), "created-by-administrator", "an administrator can, and the list shows it")
	})

	t.Run("gavelspaces-02", func(t *testing.T) {
		project := gprProject(t, s, "gs02")
		administrator.expect(t, http.StatusCreated, gprCreate("g02"))
		administrator.expect(t, http.StatusNoContent, gprAdd("g02", project))
		for who, c := range notAdministrators {
			status, body := c.send(t, gprDrop("g02"))
			assert.Equal(t, http.StatusForbidden, status, "%s: %s", who, body)
		}
		assert.Equal(t, []string{"gs02"}, gprMembersOK(t, administrator, "g02"))

		administrator.expect(t, http.StatusNoContent, gprDrop("g02"))
		status, _ := gprMembers(t, administrator, "g02")
		assert.Equal(t, http.StatusNotFound, status, "an administrator can")
	})

	t.Run("gavelspaces-03", func(t *testing.T) {
		administrator.expect(t, http.StatusCreated, gprCreate("g03"))
		refused := gprProject(t, s, "gs03a")
		allowed := gprProject(t, s, "gs03b")
		for who, c := range notAdministrators {
			status, body := c.send(t, gprAdd("g03", refused))
			assert.Equal(t, http.StatusForbidden, status, "%s: %s", who, body)
		}
		assert.Empty(t, gprMembersOK(t, administrator, "g03"))

		administrator.expect(t, http.StatusNoContent, gprAdd("g03", allowed))
		assert.Equal(t, []string{"gs03b"}, gprMembersOK(t, administrator, "g03"))
	})

	t.Run("gavelspaces-04", func(t *testing.T) {
		kept := gprProject(t, s, "gs04a")
		removable := gprProject(t, s, "gs04b")
		administrator.expect(t, http.StatusCreated, gprCreate("g04"))
		administrator.expect(t, http.StatusNoContent, gprAdd("g04", kept))
		administrator.expect(t, http.StatusNoContent, gprAdd("g04", removable))
		for who, c := range notAdministrators {
			status, body := c.send(t, gprTakeOut("g04", kept))
			assert.Equal(t, http.StatusForbidden, status, "%s: %s", who, body)
		}
		assert.ElementsMatch(t, []string{"gs04a", "gs04b"}, gprMembersOK(t, administrator, "g04"))

		administrator.expect(t, http.StatusNoContent, gprTakeOut("g04", removable))
		assert.Equal(t, []string{"gs04a"}, gprMembersOK(t, administrator, "g04"))
	})

	t.Run("gavelspaces-05", func(t *testing.T) {
		gprProject(t, s, "gs05")
		namesBefore := gprNames(t, administrator)
		administrator.expect(t, http.StatusCreated, gprCreate("g05-existing"))
		for who, c := range map[string]caller{"ingest": ingestOnly, "read": readOnly} {
			status, body := c.send(t, gprDeclare("g05-new", "gs05"))
			assert.Equal(t, http.StatusForbidden, status, "%s creating: %s", who, body)
			status, body = c.send(t, gprDeclare("g05-existing", "gs05"))
			assert.Equal(t, http.StatusForbidden, status, "%s adding: %s", who, body)
		}
		status, _ := gprMembers(t, administrator, "g05-new")
		assert.Equal(t, http.StatusNotFound, status, "nothing was created")
		assert.Empty(t, gprMembersOK(t, administrator, "g05-existing"), "nothing was added")
		assert.ElementsMatch(t, append(namesBefore, "g05-existing"), gprNames(t, administrator))

		answer := gprDecode(t, syncing.expect(t, http.StatusOK, gprDeclare("g05-existing", "gs05")))
		assert.Equal(t, []any{"gs05"}, answer["added"], "a token with project_sync can")
	})

	t.Run("gavelspaces-06", func(t *testing.T) {
		project := gprProject(t, s, "gs06")
		administrator.expect(t, http.StatusCreated, gprCreate("g06"))
		administrator.expect(t, http.StatusNoContent, gprAdd("g06", project))
		first, _ := gprRecord(t, administrator, project, gprRunRequest{commit: "c06a", evidence: []string{gprFindings("error", "e06")}})
		gprRecord(t, administrator, project, gprRunRequest{commit: "c06b", evidence: []string{gprFindings("error", "e06")}})
		watched := []string{"/projects/gs06", "/projects/gs06/casefiles", "/casefiles/" + first, "/findings?project_id=" + project}
		before := s.snapshot(t, administrator, watched...)
		require.Len(t, gprItems(t, administrator, "/projects/gs06/casefiles"), 2)

		administrator.expect(t, http.StatusNoContent, gprDrop("g06"))

		status, _ := gprMembers(t, administrator, "g06")
		require.Equal(t, http.StatusNotFound, status, "the gavelspace is gone")
		assert.Equal(t, before, s.snapshot(t, administrator, watched...))
	})

	t.Run("gavelspaces-07", func(t *testing.T) {
		project := gprProject(t, s, "gs07")
		administrator.expect(t, http.StatusCreated, gprCreate("g07"))
		administrator.expect(t, http.StatusNoContent, gprAdd("g07", project))
		first, _ := gprRecord(t, administrator, project, gprRunRequest{commit: "c07a", evidence: []string{gprFindings("error", "e07")}})
		gprRecord(t, administrator, project, gprRunRequest{commit: "c07b", evidence: []string{gprFindings("error", "e07")}})
		watched := []string{"/projects/gs07", "/projects/gs07/casefiles", "/casefiles/" + first, "/findings?project_id=" + project}
		before := s.snapshot(t, administrator, watched...)
		require.Len(t, gprItems(t, administrator, "/projects/gs07/casefiles"), 2)

		administrator.expect(t, http.StatusNoContent, gprTakeOut("g07", project))

		assert.Empty(t, gprMembersOK(t, administrator, "g07"), "the project is out")
		assert.Equal(t, before, s.snapshot(t, administrator, watched...))
	})

	t.Run("gavelspaces-08", func(t *testing.T) {
		gprProject(t, s, "gs08a")
		gprProject(t, s, "gs08b")
		first := gprDecode(t, syncing.expect(t, http.StatusOK, gprDeclare("g08", "gs08a", "gs08b")))
		require.ElementsMatch(t, []any{"gs08a", "gs08b"}, first["added"])

		second := gprDecode(t, syncing.expect(t, http.StatusOK, gprDeclare("g08", "gs08a")))

		assert.Equal(t, []any{}, second["added"])
		assert.ElementsMatch(t, []string{"gs08a", "gs08b"}, gprMembersOK(t, administrator, "g08"))
	})

	t.Run("gavelspaces-09 and gavelspaces-18", func(t *testing.T) {
		project := gprProject(t, s, "gs09")
		administrator.expect(t, http.StatusCreated, gprCreate("g09"))
		administrator.expect(t, http.StatusNoContent, gprAdd("g09", project))

		status, body := administrator.send(t, gprCreate("g09"))

		require.Equal(t, http.StatusConflict, status, string(body))
		assert.Contains(t, gprProblemText(t, body), "already exists")
		assert.Equal(t, []string{"gs09"}, gprMembersOK(t, administrator, "g09"), "the one that exists keeps its project")
		count := 0
		for _, name := range gprNames(t, administrator) {
			if name == "g09" {
				count++
			}
		}
		assert.Equal(t, 1, count)
	})

	t.Run("gavelspaces-10 and gavelspaces-20", func(t *testing.T) {
		project := gprProject(t, s, "gs10")
		free := gprProject(t, s, "gs10free")
		administrator.expect(t, http.StatusCreated, gprCreate("g10-a"))
		administrator.expect(t, http.StatusCreated, gprCreate("g10-b"))
		administrator.expect(t, http.StatusNoContent, gprAdd("g10-a", project))

		status, body := administrator.send(t, gprAdd("g10-b", project))
		assert.Equal(t, http.StatusConflict, status, string(body))
		status, body = syncing.send(t, gprDeclare("g10-b", "gs10"))
		assert.Equal(t, http.StatusConflict, status, string(body))
		assert.Contains(t, gprProblemText(t, body), "g10-a", "the refusal names the gavelspace that has it")
		assert.Empty(t, gprMembersOK(t, administrator, "g10-b"))
		assert.Equal(t, []string{"gs10"}, gprMembersOK(t, administrator, "g10-a"))

		administrator.expect(t, http.StatusNoContent, gprAdd("g10-b", free))
		assert.Equal(t, []string{"gs10free"}, gprMembersOK(t, administrator, "g10-b"), "a free project can enter")
	})

	t.Run("gavelspaces-11", func(t *testing.T) {
		for round := range 8 {
			key := fmt.Sprintf("gs11-%d", round)
			gprProject(t, s, key)
			a, b := fmt.Sprintf("g11a-%d", round), fmt.Sprintf("g11b-%d", round)

			statuses := gprParallel(t, syncToken, s.api, gprDeclare(a, key), gprDeclare(b, key))

			sort.Ints(statuses)
			assert.Equal(t, []int{http.StatusOK, http.StatusConflict}, statuses, "round %d", round)
			inA, inB := 0, 0
			if status, keys := gprMembers(t, administrator, a); status == http.StatusOK && slices.Contains(keys, key) {
				inA = 1
			}
			if status, keys := gprMembers(t, administrator, b); status == http.StatusOK && slices.Contains(keys, key) {
				inB = 1
			}
			assert.Equal(t, 1, inA+inB, "round %d: exactly one gavelspace has it", round)
		}
	})

	t.Run("gavelspaces-12", func(t *testing.T) {
		for round := range 8 {
			first, second := fmt.Sprintf("gs12a-%d", round), fmt.Sprintf("gs12b-%d", round)
			gprProject(t, s, first)
			gprProject(t, s, second)
			name := fmt.Sprintf("g12-%d", round)

			statuses := gprParallel(t, syncToken, s.api, gprDeclare(name, first), gprDeclare(name, second))

			assert.Equal(t, []int{http.StatusOK, http.StatusOK}, statuses, "round %d", round)
			assert.ElementsMatch(t, []string{first, second}, gprMembersOK(t, administrator, name), "round %d", round)
		}
	})

	t.Run("gavelspaces-13", func(t *testing.T) {
		otherProject := gprProjectAs(t, other, "gs13-other")
		other.expect(t, http.StatusCreated, gprCreate("g13-secret"))
		other.expect(t, http.StatusNoContent, gprAdd("g13-secret", otherProject))
		require.Equal(t, []string{"gs13-other"}, gprMembersOK(t, other, "g13-secret"), "the other organization has it")

		status, body := administrator.send(t, get("/gavelspaces/g13-secret"))
		assert.Equal(t, http.StatusNotFound, status, string(body))
		madeUpStatus, madeUp := administrator.send(t, get("/gavelspaces/g13-made-up"))
		assert.Equal(t, http.StatusNotFound, madeUpStatus)
		assert.Equal(t, gprProblemText(t, madeUp), gprProblemText(t, body), "it answers as one that does not exist")
		assert.NotContains(t, gprNames(t, administrator), "g13-secret")
		status, _ = administrator.send(t, gprDrop("g13-secret"))
		assert.Equal(t, http.StatusNotFound, status)
		assert.Equal(t, []string{"gs13-other"}, gprMembersOK(t, other, "g13-secret"), "and it was not touched")
	})

	t.Run("gavelspaces-14", func(t *testing.T) {
		otherProject := gprProjectAs(t, other, "gs14-other")
		own := gprProject(t, s, "gs14-own")
		administrator.expect(t, http.StatusCreated, gprCreate("g14"))

		status, body := administrator.send(t, gprAdd("g14", otherProject))

		assert.Equal(t, http.StatusNotFound, status, string(body))
		assert.Empty(t, gprMembersOK(t, administrator, "g14"))
		administrator.expect(t, http.StatusNoContent, gprAdd("g14", own))
		assert.Equal(t, []string{"gs14-own"}, gprMembersOK(t, administrator, "g14"), "a project of the organization can")
	})

	t.Run("gavelspaces-15", func(t *testing.T) {
		status, body := syncing.send(t, gprDeclare("g15", "gs15-nobody-created-this"))

		assert.Equal(t, http.StatusNotFound, status, string(body))
		assert.Contains(t, string(body), "gs15-nobody-created-this")
		missing, _ := gprMembers(t, administrator, "g15")
		assert.Equal(t, http.StatusNotFound, missing, "the gavelspace was not created")
	})

	t.Run("gavelspaces-16", func(t *testing.T) {
		gprProject(t, s, "gs16")

		answer := gprDecode(t, syncing.expect(t, http.StatusOK, gprDeclare("g16", "gs16")))

		assert.Equal(t, true, answer["created"])
		assert.Equal(t, []any{"gs16"}, answer["added"])
		assert.Equal(t, []string{"gs16"}, gprMembersOK(t, administrator, "g16"))
	})

	t.Run("gavelspaces-17", func(t *testing.T) {
		gprProject(t, s, "gs17")
		first := gprDecode(t, syncing.expect(t, http.StatusOK, gprDeclare("g17", "gs17")))
		require.Equal(t, true, first["created"])

		second := gprDecode(t, syncing.expect(t, http.StatusOK, gprDeclare("g17", "gs17")))

		assert.Equal(t, false, second["created"])
		assert.Equal(t, []any{}, second["added"])
	})

	t.Run("gavelspaces-19", func(t *testing.T) {
		project := gprProject(t, s, "gs19")
		administrator.expect(t, http.StatusCreated, gprCreate("g19"))
		administrator.expect(t, http.StatusNoContent, gprAdd("g19", project))

		status, body := administrator.send(t, gprAdd("g19", project))

		assert.Equal(t, http.StatusConflict, status, string(body))
		assert.Equal(t, []string{"gs19"}, gprMembersOK(t, administrator, "g19"))
	})

	t.Run("gavelspaces-21", func(t *testing.T) {
		tooLong := strings.Repeat("a", 101)
		status, body := administrator.send(t, gprCreate(tooLong))
		assert.Equal(t, http.StatusBadRequest, status, string(body))
		assert.Contains(t, gprProblemText(t, body), "name")
		assert.Contains(t, gprProblemText(t, body), "100")
		assert.NotContains(t, gprNames(t, administrator), tooLong)

		exact := strings.Repeat("a", 100)
		administrator.expect(t, http.StatusCreated, gprCreate(exact))
		assert.Contains(t, gprNames(t, administrator), exact)
	})

	t.Run("gavelspaces-22", func(t *testing.T) {
		before := gprNames(t, administrator)
		for _, name := range []string{"line\nbreak", ".", ".."} {
			status, body := administrator.send(t, gprCreate(name))
			assert.Equal(t, http.StatusBadRequest, status, "%q: %s", name, body)
		}
		assert.Equal(t, before, gprNames(t, administrator), "the list has none of them")

		administrator.expect(t, http.StatusCreated, gprCreate("dots.in.the.middle"))
		assert.Contains(t, gprNames(t, administrator), "dots.in.the.middle", "a name with a dot inside is fine")
	})

	t.Run("gavelspaces-30", func(t *testing.T) {
		for _, name := range []string{"b", "a", "c"} {
			administrator.expect(t, http.StatusCreated, gprCreate(name))
		}

		names := gprNames(t, viewer)

		position := func(name string) int { return slices.Index(names, name) }
		require.NotEqual(t, -1, position("a"))
		assert.Less(t, position("a"), position("b"))
		assert.Less(t, position("b"), position("c"))
		assert.True(t, sort.StringsAreSorted(names), "%v", names)
	})

	t.Run("gavelspaces-29", func(t *testing.T) {
		workspace := copiedExample(t)
		token := s.mint(t, administrator, []string{"ingest", "project_sync", "read"}, 0).Token
		reader := s.asToken(token)
		judge := func(commit string) {
			stdout, stderr, exitCode := runGavel(t, workspace, "judge", "--project=api-gateway", "--branch=main", "--commit="+commit, "--server="+s.url, "--token="+token)
			require.True(t, exitCode == 0 || exitCode == 1, "stdout: %s\nstderr: %s", stdout, stderr)
			require.NotContains(t, stderr, "server submission failed")
		}

		judge("space-one")
		require.Equal(t, []string{"api-gateway"}, gprMembersOK(t, reader, "example-go-repo"), "the first run declared it")
		project := gprRead(t, reader, "/projects/api-gateway")["id"].(string)
		administrator.expect(t, http.StatusNoContent, gprTakeOut("example-go-repo", project))
		require.Empty(t, gprMembersOK(t, reader, "example-go-repo"), "taken out by hand")

		judge("space-two")

		assert.Equal(t, []string{"api-gateway"}, gprMembersOK(t, reader, "example-go-repo"))
	})
}
