package v1integration_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	casefileget "github.com/usegavel/gavel/core/casefile/application/get"
	findinglist "github.com/usegavel/gavel/core/casefile/application/listfindings"
)

var seededFindings = 3

func seedCaseFile(f *testFixture, projectID string) string {
	caseFileID := uuid.NewString()
	f.casefiles.putDetail(&casefileget.CaseFileDetail{
		ID:               caseFileID,
		ProjectID:        projectID,
		CommitSHA:        "abc123",
		Branch:           "main",
		StartedAt:        time.Date(2026, time.June, 6, 9, 0, 0, 0, time.UTC),
		VerdictOutcome:   "pass",
		TotalFindings:    &seededFindings,
		NewFindings:      1,
		ExistingFindings: 2,
		ResolvedFindings: 0,
		CreatedAt:        time.Date(2026, time.June, 6, 9, 0, 0, 0, time.UTC),
		Evidences:        []casefileget.EvidenceSummary{},
		Rulings:          []casefileget.RulingView{},
	})
	return caseFileID
}

func TestGetCaseFile_Success(t *testing.T) {
	f := newTestFixture(t)
	cookie := f.loginCookie(t, adminEmail, adminPassword)
	caseFileID := seedCaseFile(f, uuid.NewString())

	res := f.do(t, http.MethodGet, "/casefiles/"+caseFileID, nil, cookie)
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	var body struct {
		ID             string `json:"id"`
		VerdictOutcome string `json:"verdict_outcome"`
	}
	mustDecode(t, res.Body.Bytes(), &body)
	require.Equal(t, caseFileID, body.ID)
	require.Equal(t, "pass", body.VerdictOutcome)
}

func TestGetCaseFile_NotFound(t *testing.T) {
	f := newTestFixture(t)
	cookie := f.loginCookie(t, adminEmail, adminPassword)

	res := f.do(t, http.MethodGet, "/casefiles/"+uuid.NewString(), nil, cookie)
	require.Equal(t, http.StatusNotFound, res.Code)
}

func TestListFindings_Empty(t *testing.T) {
	f := newTestFixture(t)
	cookie := f.loginCookie(t, adminEmail, adminPassword)

	res := f.do(t, http.MethodGet, "/findings", nil, cookie)
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
}

func TestListFindings_FiltersBySeverity(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)

	fixture.casefiles.putFinding(findinglist.FindingView{
		Tool: "golangci-lint", RuleID: "errcheck", Severity: "error",
		FilePath: "main.go", Line: 1, Message: "x", FingerprintID: "fp1",
		Status: "new", Source: "lint", CommitSHA: "abc", ProjectKey: "core",
	})
	fixture.casefiles.putFinding(findinglist.FindingView{
		Tool: "golangci-lint", RuleID: "ineffassign", Severity: "warning",
		FilePath: "main.go", Line: 2, Message: "y", FingerprintID: "fp2",
		Status: "new", Source: "lint", CommitSHA: "abc", ProjectKey: "core",
	})

	res := fixture.do(t, http.MethodGet, "/findings?severity=error", nil, cookie)
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	var body struct {
		Items []struct {
			Severity string `json:"severity"`
		} `json:"items"`
	}
	mustDecode(t, res.Body.Bytes(), &body)
	require.Len(t, body.Items, 1)
	require.Equal(t, "error", body.Items[0].Severity)
}

func TestListFindings_FiltersByAnyPartOfThePathWhateverTheCase(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	for index, path := range []string{"services/payments/handler.go", "services/web/index.ts"} {
		fixture.casefiles.putFinding(findinglist.FindingView{
			Tool: "golangci-lint", RuleID: "errcheck", Severity: "error",
			FilePath: path, Line: 1, Message: "x", FingerprintID: fmt.Sprintf("fp%d", index),
			Status: "new", Source: "lint", CommitSHA: "abc", ProjectKey: "core",
		})
	}

	res := fixture.do(t, http.MethodGet, "/findings?file_path=PAYMENTS/HAND", nil, cookie)

	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	var body struct {
		Items []struct {
			FilePath string `json:"file_path"`
		} `json:"items"`
	}
	mustDecode(t, res.Body.Bytes(), &body)
	require.Len(t, body.Items, 1)
	require.Equal(t, "services/payments/handler.go", body.Items[0].FilePath)
}

func TestFindingsHistory_AnswersTheSevenDaysEndingTodayByDefault(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)

	res := fixture.do(t, http.MethodGet, "/findings/history?gavelspace=core", nil, cookie)

	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	var body struct {
		Items []struct {
			Day           string `json:"day"`
			TotalFindings int    `json:"total_findings"`
		} `json:"items"`
	}
	mustDecode(t, res.Body.Bytes(), &body)
	require.Len(t, body.Items, 7)
	require.Equal(t, testNow.UTC().Format(time.DateOnly), body.Items[6].Day)
	require.Equal(t, testNow.UTC().AddDate(0, 0, -6).Format(time.DateOnly), body.Items[0].Day)
}

func TestFindingsHistory_RefusesAWindowOrAGavelspaceThatIsNotOne(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)

	for _, target := range []string{
		"/findings/history",
		"/findings/history?gavelspace=",
		"/findings/history?gavelspace=core&days=0",
		"/findings/history?gavelspace=core&days=91",
		"/findings/history?gavelspace=core&days=-2",
		"/findings/history?gavelspace=core&days=week",
	} {
		res := fixture.do(t, http.MethodGet, target, nil, cookie)
		require.Equal(t, http.StatusBadRequest, res.Code, "%s: %s", target, res.Body.String())
	}
}

func TestFindingsHistory_AcceptsTheLimitsOfTheWindow(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)

	for _, days := range []string{"1", "90"} {
		res := fixture.do(t, http.MethodGet, "/findings/history?gavelspace=core&days="+days, nil, cookie)
		require.Equal(t, http.StatusOK, res.Code, "days=%s: %s", days, res.Body.String())
	}
}

func TestGetCaseFile_AlwaysSaysWhetherAGateJudgedTheRun(t *testing.T) {
	f := newTestFixture(t)
	cookie := f.loginCookie(t, adminEmail, adminPassword)
	caseFileID := seedCaseFile(f, uuid.NewString())

	res := f.do(t, http.MethodGet, "/casefiles/"+caseFileID, nil, cookie)

	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	var body map[string]any
	mustDecode(t, res.Body.Bytes(), &body)
	require.Contains(t, body, "judged_by_gate")
	require.Equal(t, false, body["judged_by_gate"])
}
