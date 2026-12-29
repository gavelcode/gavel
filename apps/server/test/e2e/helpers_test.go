//go:build e2e

package e2e_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
)

func ownDatabase(t *testing.T, purpose string) (string, *database.DB) {
	t.Helper()
	ctx := context.Background()
	sharedDSN := testkit.TestDSN(t)
	admin, err := database.Open(ctx, sharedDSN)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, admin.Close()) })

	name := testkit.OwnDatabaseName(purpose)
	_, err = admin.DB.ExecContext(ctx, "CREATE DATABASE "+name)
	require.NoError(t, err)
	dsn := strings.Replace(sharedDSN, "/gaveltest?", "/"+name+"?", 1)
	require.NotEqual(t, sharedDSN, dsn, "the database of the tests must be named gaveltest")

	own, err := database.Open(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, own.Close())
		_, dropErr := admin.DB.ExecContext(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)")
		require.NoError(t, dropErr)
	})
	return dsn, own
}

func restoreDump(t *testing.T, dsn, dump string) {
	t.Helper()
	loader, err := database.Open(context.Background(), dsn)
	require.NoError(t, err)
	defer func() { require.NoError(t, loader.Close()) }()
	_, err = loader.DB.ExecContext(context.Background(), dump)
	require.NoError(t, err, "restore the dump")
}

func answerOf(t *testing.T, url string, cookie *http.Cookie, bearer string, into any) {
	t.Helper()
	status, body := sendJSON(t, http.MethodGet, url, "", cookie, bearer)
	require.Equal(t, http.StatusOK, status, "GET %s: %s", url, body)
	require.NoError(t, json.Unmarshal(body, into), "GET %s: %s", url, body)
}

type projectOnServer struct {
	ID  string `json:"project_id"`
	Key string
}

func createProject(t *testing.T, serverURL string, cookie *http.Cookie, key string) projectOnServer {
	t.Helper()
	status, body := sendJSON(t, http.MethodPost, serverURL+"/api/v1/projects",
		fmt.Sprintf(`{"key":%q,"name":%q,"target_pattern":"//..."}`, key, key), cookie, "")
	require.Equal(t, http.StatusCreated, status, string(body))
	created := projectOnServer{Key: key}
	require.NoError(t, json.Unmarshal(body, &created))
	return created
}

type sender struct {
	api   string
	token string
}

func (s sender) call(method, path, body string) (int, []byte, error) {
	req, err := http.NewRequest(method, s.api+path, bytes.NewBufferString(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+s.token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(resp.Body); err != nil {
		return 0, nil, err
	}
	return resp.StatusCode, buf.Bytes(), nil
}

func (s sender) open(projectID, commit, startedAt string) (string, error) {
	started := ""
	if startedAt != "" {
		started = fmt.Sprintf(`,"started_at":%q`, startedAt)
	}
	status, body, err := s.call(http.MethodPost, "/casefiles",
		fmt.Sprintf(`{"project_id":%q,"commit_sha":%q,"branch":"main"%s}`, projectID, commit, started))
	if err != nil {
		return "", err
	}
	if status != http.StatusCreated {
		return "", fmt.Errorf("open a run of %s: %d %s", commit, status, body)
	}
	var opened struct {
		ID string `json:"case_file_id"`
	}
	if err := json.Unmarshal(body, &opened); err != nil {
		return "", err
	}
	return opened.ID, nil
}

func (s sender) add(runID, evidence string) error {
	status, body, err := s.call(http.MethodPost, "/casefiles/"+runID+"/evidence", evidence)
	if err != nil {
		return err
	}
	if status != http.StatusCreated {
		return fmt.Errorf("evidence of %s: %d %s", runID, status, body)
	}
	return nil
}

func (s sender) finalize(runID string) error {
	status, body, err := s.call(http.MethodPost, "/casefiles/"+runID+"/finalize", `{"tests":"passed"}`)
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return fmt.Errorf("finalize %s: %d %s", runID, status, body)
	}
	return nil
}

func findingsEvidence(fingerprints ...string) string {
	items := make([]string, 0, len(fingerprints))
	for _, fingerprint := range fingerprints {
		items = append(items, fmt.Sprintf(`{"tool":"t","rule_id":"r","severity":"note","file_path":"%s.go","line":1,"message":"m","fingerprint":%q}`, fingerprint, fingerprint))
	}
	return fmt.Sprintf(`{"subtype":"code_quality","source":"lint","collected_at":"2026-01-01T00:00:00Z","findings":[%s]}`, strings.Join(items, ","))
}

func coverageEvidence(covered, total int) string {
	return fmt.Sprintf(`{"subtype":"coverage","source":"unit","collected_at":"2026-01-01T00:00:00Z","coverage":{"covered_lines":%d,"total_lines":%d,"by_language":[]}}`, covered, total)
}

func (s sender) run(projectID, commit, startedAt string, evidence ...string) (string, error) {
	runID, err := s.open(projectID, commit, startedAt)
	if err != nil {
		return "", err
	}
	if err := s.send(runID, evidence...); err != nil {
		return "", err
	}
	return runID, nil
}

func (s sender) send(runID string, evidence ...string) error {
	for _, piece := range evidence {
		if err := s.add(runID, piece); err != nil {
			return err
		}
	}
	return s.finalize(runID)
}
