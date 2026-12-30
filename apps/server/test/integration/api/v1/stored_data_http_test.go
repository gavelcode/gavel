package v1integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	authcreateuser "github.com/usegavel/gavel/core/authentication/application/createuser"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

const storedPersonEmail = "person@example.com"

func (s storedServer) idOf(t *testing.T, rec interface {
	Bytes() []byte
}, field string) string {
	t.Helper()
	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Bytes(), &body))
	id, ok := body[field].(string)
	require.True(t, ok, "%s in %s", field, string(rec.Bytes()))
	return id
}

func (s storedServer) tenantID(t *testing.T) string {
	t.Helper()
	var id string
	require.NoError(t, s.db.QueryRowContext(context.Background(), `SELECT id FROM iam_tenants LIMIT 1`).Scan(&id))
	return id
}

func (s storedServer) judgedRun(t *testing.T, projectID, commit string) string {
	t.Helper()
	opened := s.send(t, http.MethodPost, "/casefiles", `{"project_id":"`+projectID+`","commit_sha":"`+commit+`","branch":"main"}`)
	require.Equal(t, http.StatusCreated, opened.Code, opened.Body.String())
	caseFileID := s.idOf(t, opened.Body, "case_file_id")
	evidence := `{"subtype":"code_quality","source":"golangci-lint","collected_at":"2026-06-06T09:00:00Z","findings":[` +
		`{"tool":"golangci-lint","rule_id":"errcheck","severity":"error","file_path":"main.go","line":1,"message":"unchecked","fingerprint":"f1"}]}`
	ingested := s.send(t, http.MethodPost, "/casefiles/"+caseFileID+"/evidence", evidence)
	require.Equal(t, http.StatusCreated, ingested.Code, ingested.Body.String())
	return caseFileID
}

func TestStoredDataThatCannotBeReadIsAnInternalErrorOverHTTP(t *testing.T) {
	server := serverOverPostgres(t)
	created := server.send(t, http.MethodPost, "/projects", `{"key":"p","name":"P","target_pattern":"//..."}`)
	require.Equal(t, http.StatusCreated, created.Code, created.Body.String())
	projectID := server.idOf(t, created.Body, "project_id")

	judged := server.judgedRun(t, projectID, "abc123")
	finalized := server.send(t, http.MethodPost, "/casefiles/"+judged+"/finalize", `{"tests":"passed"}`)
	require.Equal(t, http.StatusOK, finalized.Code, finalized.Body.String())
	filing := `{"number":1,"title":"Fix","petitioner":"ana","source_branch":"feature","target_branch":"main","commit_sha":"abc123","run_branch":"main"}`
	filed := server.send(t, http.MethodPost, "/projects/p/pleadings", filing)
	require.Equal(t, http.StatusCreated, filed.Code, filed.Body.String())
	open := server.judgedRun(t, projectID, "def456")

	command, err := authcreateuser.NewCommand(server.tenantID(t), storedPersonEmail, "Person", "viewer", "person-password-1", uservo.RoleAdmin.Permissions().Strings(), time.Now().UTC())
	require.NoError(t, err)
	person, err := server.createUser.Execute(context.Background(), command)
	require.NoError(t, err)

	for _, statement := range []string{
		`UPDATE iam_users SET display_name = '' WHERE email = '` + storedPersonEmail + `'`,
		`UPDATE evidences SET source = '' WHERE casefile_id = '` + open + `'`,
		`INSERT INTO project_quality_gate_rules (project_id, subtype, strategy_type, strategy_params, sort_order) VALUES ('` + projectID + `', 'coverage', 'min_percentage', '{"min": 180}', 0)`,
		`UPDATE pleadings SET title = ''`,
	} {
		_, err := server.db.ExecContext(context.Background(), statement)
		require.NoError(t, err)
	}

	requests := []struct {
		name   string
		method string
		target string
		body   string
		reason string
	}{
		{"login of a person stored without a name", http.MethodPost, "/sessions", `{"email":"` + storedPersonEmail + `","password":"person-password-1"}`, "display name"},
		{"changing a person stored without a name", http.MethodPatch, "/admin/users/" + person.UserID, `{"role":"maintainer"}`, "display name"},
		{"the tokens of a person stored without a name", http.MethodGet, "/admin/users/" + person.UserID + "/tokens", "", "display name"},
		{"a project with a stored rule that is no longer valid", http.MethodGet, "/projects/p", "", "between 0 and 100"},
		{"filing again a pleading stored without a title", http.MethodPost, "/projects/p/pleadings", filing, "title must not be empty"},
		{"finalizing a run with evidence stored without a source", http.MethodPost, "/casefiles/" + open + "/finalize", `{"tests":"passed"}`, "source must not be empty"},
	}
	for _, request := range requests {
		t.Run(request.name, func(t *testing.T) {
			server.logs.Reset()

			rec := server.send(t, request.method, request.target, request.body)

			assert.Equal(t, http.StatusInternalServerError, rec.Code, rec.Body.String())
			assert.Contains(t, rec.Body.String(), "internal error, reference ")
			assert.NotContains(t, rec.Body.String(), request.reason)
			assert.NotContains(t, rec.Body.String(), "cannot be read")
			assert.Contains(t, server.logs.String(), "cannot be read")
			assert.Contains(t, strings.ToLower(server.logs.String()), request.reason)
		})
	}
}

func TestStoredReferencesAcrossContextsThatCannotBeReadAreInternalErrorsOverHTTP(t *testing.T) {
	for _, scenario := range []struct {
		name      string
		statement string
		requests  func(pleadingID string) []string
		reason    string
	}{
		{
			name:      "a project stored without a default branch",
			statement: `UPDATE projects SET default_branch = ''`,
			requests:  func(string) []string { return []string{"/projects", "/projects/p"} },
			reason:    "branch",
		},
		{
			name:      "a pleading stored without the branch of its run",
			statement: `UPDATE pleadings SET run_branch = ''`,
			requests:  func(id string) []string { return []string{"/pleadings", "/pleadings/" + id} },
			reason:    "branch",
		},
		{
			name:      "a pleading stored without the commit of its run",
			statement: `UPDATE pleadings SET commit_sha = ''`,
			requests:  func(id string) []string { return []string{"/pleadings", "/pleadings/" + id} },
			reason:    "commitsha",
		},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			server := serverOverPostgres(t)
			created := server.send(t, http.MethodPost, "/projects", `{"key":"p","name":"P","target_pattern":"//..."}`)
			require.Equal(t, http.StatusCreated, created.Code, created.Body.String())
			judged := server.judgedRun(t, server.idOf(t, created.Body, "project_id"), "abc123")
			finalized := server.send(t, http.MethodPost, "/casefiles/"+judged+"/finalize", `{"tests":"passed"}`)
			require.Equal(t, http.StatusOK, finalized.Code, finalized.Body.String())
			filing := `{"number":1,"title":"Fix","petitioner":"ana","source_branch":"feature","target_branch":"main","commit_sha":"abc123","run_branch":"main"}`
			filed := server.send(t, http.MethodPost, "/projects/p/pleadings", filing)
			require.Equal(t, http.StatusCreated, filed.Code, filed.Body.String())
			var pleadingID string
			require.NoError(t, server.db.QueryRowContext(context.Background(), `SELECT id FROM pleadings`).Scan(&pleadingID))
			_, err := server.db.ExecContext(context.Background(), scenario.statement)
			require.NoError(t, err)

			for _, target := range scenario.requests(pleadingID) {
				server.logs.Reset()

				rec := server.send(t, http.MethodGet, target, "")

				assert.Equal(t, http.StatusInternalServerError, rec.Code, target+" "+rec.Body.String())
				assert.Contains(t, rec.Body.String(), "internal error, reference ")
				assert.Contains(t, server.logs.String(), "cannot be read", target)
				assert.Contains(t, strings.ToLower(server.logs.String()), scenario.reason, target)
			}
		})
	}
}

const brokenEmail = "ops@corp.com,"

func TestAPersonWhoseStoredEmailIsNoLongerValidDoesNotTakeTheListDown(t *testing.T) {
	server := serverOverPostgres(t)
	command, err := authcreateuser.NewCommand(server.tenantID(t), storedPersonEmail, "Person", "viewer", "person-password-1", uservo.RoleAdmin.Permissions().Strings(), time.Now().UTC())
	require.NoError(t, err)
	person, err := server.createUser.Execute(context.Background(), command)
	require.NoError(t, err)
	_, err = server.db.ExecContext(context.Background(), `UPDATE iam_users SET email = $1 WHERE email = $2`, brokenEmail, storedPersonEmail)
	require.NoError(t, err)

	listed := server.send(t, http.MethodGet, "/admin/users", "")
	changed := server.send(t, http.MethodPatch, "/admin/users/"+person.UserID, `{"role":"maintainer"}`)

	require.Equal(t, http.StatusOK, listed.Code, listed.Body.String())
	assert.Contains(t, listed.Body.String(), `"email":"`+brokenEmail+`"`)
	require.Equal(t, http.StatusOK, changed.Code, changed.Body.String())
	assert.Contains(t, changed.Body.String(), `"email":"`+brokenEmail+`"`)
	assert.Contains(t, changed.Body.String(), `"role":"maintainer"`)
}

func TestWhoAmIAnswersTheStoredEmailEvenWhenItIsNoLongerValid(t *testing.T) {
	server := serverOverPostgres(t)
	_, err := server.db.ExecContext(context.Background(), `UPDATE iam_users SET email = $1`, brokenEmail)
	require.NoError(t, err)

	rec := server.send(t, http.MethodGet, "/me", "")

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"email":"`+brokenEmail+`"`)
}
