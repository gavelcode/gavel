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
