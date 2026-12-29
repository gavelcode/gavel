package v1integration

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	memcasefile "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
)

type failingCaseFileSaves struct {
	*memcasefile.CaseFileRepository
	err error
}

func (saves *failingCaseFileSaves) Save(ctx context.Context, caseFile casefileagg.CaseFile) error {
	if saves.err != nil {
		return saves.err
	}
	return saves.CaseFileRepository.Save(ctx, caseFile)
}

func TestAConflictOfARunChangedAtTheSameTimeSaysThatSendingItAgainIsSafe(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	project := seedProjectInRepo(t, fixture)
	created := fixture.do(t, http.MethodPost, "/casefiles", map[string]any{"project_id": project.ID().String(), "commit_sha": "abc123", "branch": "main"}, cookie)
	require.Equal(t, http.StatusCreated, created.Code, created.Body.String())
	var run struct {
		CaseFileID string `json:"case_file_id"`
	}
	mustDecode(t, created.Body.Bytes(), &run)
	ingested := fixture.do(t, http.MethodPost, "/casefiles/"+run.CaseFileID+"/evidence", map[string]any{
		"subtype":      "code_quality",
		"source":       "golangci-lint",
		"collected_at": time.Now().UTC().Format(time.RFC3339),
		"findings":     []map[string]any{{"tool": "golangci-lint", "rule_id": "errcheck", "severity": "error", "file_path": "main.go", "line": 1, "message": "x", "fingerprint": uuid.NewString()}},
	}, cookie)
	require.Equal(t, http.StatusCreated, ingested.Code, ingested.Body.String())
	fixture.saves.err = fmt.Errorf("work of the case file in a transaction: upsert casefile: case file %s at version 21: %w", run.CaseFileID, casefileagg.ErrConcurrentUpdate)

	res := fixture.do(t, http.MethodPost, "/casefiles/"+run.CaseFileID+"/finalize", map[string]any{"tests": "passed"}, cookie)

	assert.Equal(t, http.StatusConflict, res.Code, res.Body.String())
	assert.Contains(t, res.Body.String(), "sending it again is safe")
	assert.NotContains(t, res.Body.String(), "upsert casefile")
	assert.NotContains(t, res.Body.String(), "work of the case file")
	assert.NotContains(t, res.Body.String(), "judge: save")
	assert.NotContains(t, res.Body.String(), "at version")
}

var internalSpelling = regexp.MustCompile(`\b[a-z]+[A-Z][A-Za-z]*\b`)

func TestARefusalNamesTheFieldsAsTheContractDoes(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	project := seedProjectInRepo(t, fixture)
	createProjectViaAPI(t, fixture, cookie, nil)
	gate := func(strategy map[string]any) map[string]any {
		return map[string]any{"rules": []map[string]any{{"subtype": "code_quality", "strategy": strategy}}}
	}
	scenarios := map[string]struct {
		method, path string
		body         any
	}{
		"user without a display_name":  {http.MethodPost, "/admin/users", map[string]string{"email": "x@example.com", "display_name": " ", "password": "passpass!", "role": "viewer"}},
		"run without a commit_sha":     {http.MethodPost, "/casefiles", map[string]any{"project_id": project.ID().String(), "commit_sha": " ", "branch": "main"}},
		"a new_password too short":     {http.MethodPost, "/me/password", map[string]string{"current_password": adminPassword, "new_password": "x"}},
		"a count without max_warning":  {http.MethodPost, "/projects/core/quality-gate", gate(map[string]any{"type": "count_by_severity", "count_by_severity": map[string]any{"max_error": 0, "max_note": 0}})},
		"a count that is not whole":    {http.MethodPut, "/projects/core/quality-gate", gate(map[string]any{"type": "count_by_severity", "count_by_severity": map[string]any{"max_error": 0, "max_warning": -1, "max_note": 0}})},
		"a percentage without payload": {http.MethodPut, "/projects/core/quality-gate", gate(map[string]any{"type": "min_percentage"})},
		"a percentage out of range":    {http.MethodPut, "/projects/core/quality-gate", gate(map[string]any{"type": "min_percentage", "min_percentage": map[string]any{"min": 400}})},
	}
	for name, scenario := range scenarios {
		t.Run(name, func(t *testing.T) {
			res := fixture.do(t, scenario.method, scenario.path, scenario.body, cookie)

			require.Equal(t, http.StatusBadRequest, res.Code, res.Body.String())
			assert.Empty(t, internalSpelling.FindString(res.Body.String()), res.Body.String())
		})
	}
}

func TestAGavelspaceNamedWithDotsIsRefusedSayingWhy(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)

	res := fixture.do(t, http.MethodGet, "/gavelspaces/%2E%2E", nil, cookie)

	assert.Equal(t, http.StatusBadRequest, res.Code, res.Body.String())
	assert.Contains(t, res.Body.String(), "gavelspace name")
}
