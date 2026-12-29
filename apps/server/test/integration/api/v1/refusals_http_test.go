package v1integration

import (
	"context"
	"fmt"
	"net/http"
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
