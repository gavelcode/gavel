package v1integration_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSearchOfNothingAnswersNothing(t *testing.T) {
	server := serverOverPostgres(t)

	res := server.send(t, http.MethodGet, "/search", "")

	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	assert.JSONEq(t, `{"results":[]}`, res.Body.String())
}

func TestSearchNamesWhatItFoundByTypeAndProjectAndNeverByUrl(t *testing.T) {
	server := serverOverPostgres(t)
	created := server.send(t, http.MethodPost, "/projects", `{"key":"payments","name":"Payments Service","target_pattern":"//..."}`)
	require.Equal(t, http.StatusCreated, created.Code, created.Body.String())

	res := server.send(t, http.MethodGet, "/search?q=%20PAYMENTS%20", "")

	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	var body struct {
		Results []map[string]any `json:"results"`
	}
	require.NoError(t, json.Unmarshal(res.Body.Bytes(), &body))
	require.Len(t, body.Results, 1)
	assert.Equal(t, "project", body.Results[0]["type"])
	assert.Equal(t, "Payments Service", body.Results[0]["title"])
	assert.Equal(t, "payments", body.Results[0]["project_key"])
	assert.NotContains(t, body.Results[0], "url")
	assert.NotContains(t, body.Results[0], "case_file_id")
}

func TestSearchNeedsASession(t *testing.T) {
	server := serverOverPostgres(t)

	res := server.sendWithoutASession(t, http.MethodGet, "/search?q=core")

	assert.Equal(t, http.StatusUnauthorized, res.Code, res.Body.String())
}

func searchResults(t *testing.T, server storedServer, text string) []map[string]any {
	t.Helper()
	res := server.send(t, http.MethodGet, "/search?q="+text, "")
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	var body struct {
		Results []map[string]any `json:"results"`
	}
	require.NoError(t, json.Unmarshal(res.Body.Bytes(), &body))
	return body.Results
}

func TestSearchWritesTheTextOfACaseFileAndAFindingFromWhatTheyAre(t *testing.T) {
	server := serverOverPostgres(t)
	created := server.send(t, http.MethodPost, "/projects", `{"key":"payments","name":"Payments Service","target_pattern":"//..."}`)
	require.Equal(t, http.StatusCreated, created.Code, created.Body.String())
	opened := server.send(t, http.MethodPost, "/casefiles",
		`{"project_id":"`+server.idOf(t, created.Body, "project_id")+`","commit_sha":"abc123def456","branch":"main"}`)
	require.Equal(t, http.StatusCreated, opened.Code, opened.Body.String())
	caseFileID := server.idOf(t, opened.Body, "case_file_id")
	evidence := `{"subtype":"code_quality","source":"golangci-lint","collected_at":"2026-06-06T09:00:00Z","findings":[` +
		`{"tool":"golangci-lint","rule_id":"errcheck","severity":"error","file_path":"a.go","line":5,"message":"unchecked","fingerprint":"f1"},` +
		`{"tool":"golangci-lint","rule_id":"missingdoc","severity":"warning","file_path":"b.go","line":0,"message":"whole file","fingerprint":"f2"}]}`
	ingested := server.send(t, http.MethodPost, "/casefiles/"+caseFileID+"/evidence", evidence)
	require.Equal(t, http.StatusCreated, ingested.Code, ingested.Body.String())

	pending := searchResults(t, server, "abc123")
	finalized := server.send(t, http.MethodPost, "/casefiles/"+caseFileID+"/finalize", `{"tests":"passed"}`)
	require.Equal(t, http.StatusOK, finalized.Code, finalized.Body.String())
	judged := searchResults(t, server, "abc123")
	located := searchResults(t, server, "errcheck")
	wholeFile := searchResults(t, server, "missingdoc")

	require.Len(t, pending, 1)
	assert.Equal(t, "abc123d", pending[0]["title"])
	assert.Equal(t, "main · pending", pending[0]["subtitle"])
	require.Len(t, judged, 1)
	assert.Equal(t, "main · pass", judged[0]["subtitle"])
	require.Len(t, located, 1)
	assert.Equal(t, "errcheck", located[0]["title"])
	assert.Equal(t, "a.go:5", located[0]["subtitle"])
	require.Len(t, wholeFile, 1)
	assert.Equal(t, "b.go", wholeFile[0]["subtitle"])
	assert.Equal(t, caseFileID, wholeFile[0]["case_file_id"])
	assert.Equal(t, "payments", wholeFile[0]["project_key"])
}
