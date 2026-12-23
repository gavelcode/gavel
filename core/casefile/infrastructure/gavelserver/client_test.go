package gavelserver_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/listserverruns"
	"github.com/usegavel/gavel/core/casefile/application/preparebaseline"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	"github.com/usegavel/gavel/core/casefile/infrastructure/gavelserver"
)

var (
	_ sendtoserver.Server             = (*gavelserver.Client)(nil)
	_ preparebaseline.BaselineFetcher = (*gavelserver.Client)(nil)
	_ listserverruns.Finder           = (*gavelserver.Client)(nil)
)

func TestNew_SetsAuthorizationHeader(t *testing.T) {
	var gotAuth string
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		gotAuth = req.Header.Get("Authorization")
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusNotFound)
		writeBody(t, writer, `{"detail":"not found"}`)
	}))
	defer testSrv.Close()

	apiClient, err := gavelserver.New(testSrv.URL, "my-secret-token")
	require.NoError(t, err)

	_, err = apiClient.FindProject(context.Background(), "any")
	require.Error(t, err)
	assert.Equal(t, "Bearer my-secret-token", gotAuth)
}

func TestNew_NoTokenOmitsHeader(t *testing.T) {
	var gotAuth string
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		gotAuth = req.Header.Get("Authorization")
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusNotFound)
		writeBody(t, writer, `{"detail":"not found"}`)
	}))
	defer testSrv.Close()

	apiClient, err := gavelserver.New(testSrv.URL, "")
	require.NoError(t, err)

	_, err = apiClient.FindProject(context.Background(), "any")
	require.Error(t, err)
	assert.Empty(t, gotAuth)
}

func TestFindProject_ReturnsTheID(t *testing.T) {
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "/api/v1/projects/core", req.URL.Path)

		resp := map[string]any{
			"id":             "00000000-0000-0000-0000-000000000001",
			"key":            "core",
			"name":           "Core Module",
			"default_branch": "main",
			"languages":      []string{"go"},
			"created_at":     "2026-01-01T00:00:00Z",
		}
		writer.Header().Set("Content-Type", "application/json")
		require.NoError(t, json.NewEncoder(writer).Encode(resp))
	}))
	defer testSrv.Close()

	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	projectID, err := apiClient.FindProject(context.Background(), "core")

	require.NoError(t, err)
	assert.Equal(t, "00000000-0000-0000-0000-000000000001", projectID)
}

func TestFindProject_NotFound(t *testing.T) {
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusNotFound)
		writeBody(t, writer, `{"detail":"not found"}`)
	}))
	defer testSrv.Close()

	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	_, err = apiClient.FindProject(context.Background(), "missing")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "404")
}

func TestCreateProject_ReturnsTheIDOfTheFetchedProject(t *testing.T) {
	callCount := 0
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		callCount++
		writer.Header().Set("Content-Type", "application/json")
		if req.Method == http.MethodPost {
			resp := map[string]any{
				"project_id": "00000000-0000-0000-0000-000000000002",
			}
			writer.WriteHeader(http.StatusCreated)
			require.NoError(t, json.NewEncoder(writer).Encode(resp))
			return
		}
		resp := map[string]any{
			"id":             "00000000-0000-0000-0000-000000000002",
			"key":            "new-proj",
			"name":           "New Project",
			"default_branch": "main",
			"languages":      []string{},
			"created_at":     "2026-01-01T00:00:00Z",
		}
		require.NoError(t, json.NewEncoder(writer).Encode(resp))
	}))
	defer testSrv.Close()

	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	projectID, err := apiClient.CreateProject(context.Background(), "new-proj", "New Project", "//new/...")

	require.NoError(t, err)
	assert.Equal(t, "00000000-0000-0000-0000-000000000002", projectID)
	assert.Equal(t, 2, callCount)
}

func TestCreateProject_ServerError(t *testing.T) {
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusInternalServerError)
		writeBody(t, writer, `{"detail":"internal"}`)
	}))
	defer testSrv.Close()

	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	_, err = apiClient.CreateProject(context.Background(), "x", "X", "//x/...")
	assert.Error(t, err)
}

func TestOpenCaseFile_ReturnsID(t *testing.T) {
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/api/v1/casefiles", req.URL.Path)

		resp := map[string]any{
			"case_file_id": "00000000-0000-0000-0000-000000000003",
		}
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusCreated)
		require.NoError(t, json.NewEncoder(writer).Encode(resp))
	}))
	defer testSrv.Close()

	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	caseFileID, err := apiClient.OpenCaseFile(context.Background(), "00000000-0000-0000-0000-000000000099", "abc123", "main")

	require.NoError(t, err)
	assert.Equal(t, "00000000-0000-0000-0000-000000000003", caseFileID)
}

func TestOpenCaseFile_ServerRejects(t *testing.T) {
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusBadRequest)
		writeBody(t, writer, `{"detail":"bad"}`)
	}))
	defer testSrv.Close()

	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	_, err = apiClient.OpenCaseFile(context.Background(), "00000000-0000-0000-0000-000000000099", "abc", "main")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "400")
}

func TestIngestEvidence_PostsTheEvidence(t *testing.T) {
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Contains(t, req.URL.Path, "/evidence")

		resp := map[string]any{
			"evidence_id": "00000000-0000-0000-0000-000000000004",
		}
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusCreated)
		require.NoError(t, json.NewEncoder(writer).Encode(resp))
	}))
	defer testSrv.Close()

	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	err = apiClient.IngestEvidence(context.Background(),
		"00000000-0000-0000-0000-000000000003",
		evidencedto.Evidence{
			Subtype:     "code_quality",
			Source:      "golangci-lint",
			CollectedAt: time.Now().UTC(),
		},
	)

	require.NoError(t, err)
}

func TestFinalize_SendsTheVerdictAndTheCounters(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	var gotBody map[string]any
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Contains(t, req.URL.Path, "/finalize")
		require.NoError(t, json.NewDecoder(req.Body).Decode(&gotBody))
		resp := map[string]any{
			"case_file_id": "00000000-0000-0000-0000-000000000003",
			"verdict":      map[string]any{"outcome": "pass", "evaluated_at": now.Format(time.RFC3339)},
			"counters": map[string]any{
				"findings_count": 10, "coverage_percent": 92.5, "new_count": 2,
				"existing_count": 7, "resolved_count": 1, "has_tracking": true,
			},
		}
		writer.Header().Set("Content-Type", "application/json")
		require.NoError(t, json.NewEncoder(writer).Encode(resp))
	}))
	defer testSrv.Close()

	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	err = apiClient.Finalize(context.Background(),
		"00000000-0000-0000-0000-000000000003",
		sendtoserver.Verdict{
			Outcome:     "pass",
			EvaluatedAt: now,
			Rulings:     []sendtoserver.Ruling{{Subtype: "code_quality", Passed: true, Detail: "0 new findings"}},
		},
		sendtoserver.Counters{FindingsCount: 10, CoveragePercent: 92.5, NewCount: 2, ExistingCount: 7, ResolvedCount: 1, HasTracking: true},
	)

	require.NoError(t, err)
	verdict, ok := gotBody["verdict"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "pass", verdict["outcome"])
	assert.Equal(t, now.Format(time.RFC3339), verdict["evaluated_at"])
	assert.Equal(t, []any{map[string]any{"subtype": "code_quality", "passed": true, "detail": "0 new findings"}}, verdict["rulings"])
	assert.Equal(t, map[string]any{
		"findings_count": float64(10), "coverage_percent": 92.5, "new_count": float64(2),
		"existing_count": float64(7), "resolved_count": float64(1), "has_tracking": true,
	}, gotBody["counters"])
}

func TestFinalize_ServerError(t *testing.T) {
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusInternalServerError)
		writeBody(t, writer, `{"detail":"fail"}`)
	}))
	defer testSrv.Close()

	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	err = apiClient.Finalize(context.Background(),
		"00000000-0000-0000-0000-000000000003",
		sendtoserver.Verdict{Outcome: "pass", EvaluatedAt: time.Now()},
		sendtoserver.Counters{},
	)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "finalize: status 500")
}

func TestFetchBaseline_ReturnsData(t *testing.T) {
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Contains(t, req.URL.Path, "/baseline")
		assert.Equal(t, "main", req.URL.Query().Get("branch"))

		resp := map[string]any{
			"fingerprints":     []string{"fp-1", "fp-2"},
			"architecture_ids": []string{"arch-1"},
			"has_previous":     true,
		}
		writer.Header().Set("Content-Type", "application/json")
		require.NoError(t, json.NewEncoder(writer).Encode(resp))
	}))
	defer testSrv.Close()

	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	baseline, err := apiClient.FetchBaseline(context.Background(), "core", "main")

	require.NoError(t, err)
	assert.Equal(t, []string{"fp-1", "fp-2"}, baseline.Fingerprints)
	assert.Equal(t, []string{"arch-1"}, baseline.ArchViolationIDs)
	assert.True(t, baseline.HasPrevious)
}

func fetchBaselineFrom(t *testing.T, resp map[string]any) *preparebaseline.RemoteBaseline {
	t.Helper()
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		require.NoError(t, json.NewEncoder(writer).Encode(resp))
	}))
	t.Cleanup(testSrv.Close)
	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	baseline, err := apiClient.FetchBaseline(context.Background(), "core", "main")

	require.NoError(t, err)
	return baseline
}

func TestFetchBaseline_ViolationsAreKnownWhenTheFlagSaysSo(t *testing.T) {
	baseline := fetchBaselineFrom(t, map[string]any{
		"fingerprints": []string{"fp-1"}, "architecture_ids": []string{}, "architecture_known": true, "has_previous": true,
	})

	assert.True(t, baseline.ArchViolationsKnown)
	assert.Empty(t, baseline.ArchViolationIDs)
}

func TestFetchBaseline_ViolationsAreKnownWhenTheListIsNotEmpty(t *testing.T) {
	baseline := fetchBaselineFrom(t, map[string]any{
		"fingerprints": []string{"fp-1"}, "architecture_ids": []string{"arch-1"}, "has_previous": true,
	})

	assert.True(t, baseline.ArchViolationsKnown)
}

func TestFetchBaseline_AnOlderServerWithAnEmptyListDoesNotKnowTheViolations(t *testing.T) {
	baseline := fetchBaselineFrom(t, map[string]any{
		"fingerprints": []string{"fp-1"}, "architecture_ids": []string{}, "has_previous": true,
	})

	assert.False(t, baseline.ArchViolationsKnown)
}

func TestFetchBaseline_AFalseFlagWithAnEmptyListDoesNotKnowTheViolations(t *testing.T) {
	baseline := fetchBaselineFrom(t, map[string]any{
		"fingerprints": []string{"fp-1"}, "architecture_ids": []string{}, "architecture_known": false, "has_previous": true,
	})

	assert.False(t, baseline.ArchViolationsKnown)
}

func TestFetchBaseline_NotFound(t *testing.T) {
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusNotFound)
		writeBody(t, writer, `{"detail":"not found"}`)
	}))
	defer testSrv.Close()

	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	_, err = apiClient.FetchBaseline(context.Background(), "core", "main")
	assert.Error(t, err)
}

func TestFilePleading_Posts(t *testing.T) {
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Contains(t, req.URL.Path, "/pleadings")

		resp := map[string]any{
			"pleading_id": "00000000-0000-0000-0000-000000000005",
		}
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusCreated)
		require.NoError(t, json.NewEncoder(writer).Encode(resp))
	}))
	defer testSrv.Close()

	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	err = apiClient.FilePleading(context.Background(), sendtoserver.PleadingFiling{
		Project: "core", Number: 42, Title: "Fix bug", Petitioner: "jorge",
		SourceBranch: "fix/bug", TargetBranch: "main", CommitSHA: "abc123",
	})

	require.NoError(t, err)
}

func TestFilePleading_ServerRejects(t *testing.T) {
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusBadRequest)
		writeBody(t, writer, `{"detail":"bad"}`)
	}))
	defer testSrv.Close()

	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	err = apiClient.FilePleading(context.Background(), sendtoserver.PleadingFiling{Project: "core", Number: 1, Title: "t", Petitioner: "a", SourceBranch: "b", TargetBranch: "c", CommitSHA: "d"})
	assert.Error(t, err)
}

func TestUploadSource_Success(t *testing.T) {
	var gotBody map[string]any
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Contains(t, req.URL.Path, "/source")
		require.NoError(t, json.NewDecoder(req.Body).Decode(&gotBody))
		writer.WriteHeader(http.StatusNoContent)
	}))
	defer testSrv.Close()

	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	err = apiClient.UploadSource(context.Background(), "core", "abc123", []sendtoserver.SourceFile{
		{Path: "main.go", Content: "package main"},
	})

	require.NoError(t, err)
	assert.Equal(t, "abc123", gotBody["commit"])
}

func TestUploadSource_EmptyFilesSkips(t *testing.T) {
	apiClient, err := gavelserver.New("http://unused", "tok")
	require.NoError(t, err)

	err = apiClient.UploadSource(context.Background(), "core", "abc", nil)
	require.NoError(t, err)
}

func TestUploadSource_ServerError(t *testing.T) {
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusInternalServerError)
	}))
	defer testSrv.Close()

	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	err = apiClient.UploadSource(context.Background(), "core", "abc", []sendtoserver.SourceFile{
		{Path: "x.go", Content: "x"},
	})
	assert.Error(t, err)
}

func TestEvidenceToWire_FindingsEvidence(t *testing.T) {
	input := evidencedto.Evidence{
		ID:          "ev-1",
		Subtype:     "code_quality",
		Source:      "golangci-lint",
		CollectedAt: time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC),
		Findings: []evidencedto.Finding{
			{
				Tool:          "golangci-lint",
				RuleID:        "varnamelen",
				Severity:      "error",
				FilePath:      "main.go",
				Line:          10,
				Message:       "too short",
				FingerprintID: "fp-1",
			},
		},
	}

	wire := gavelserver.EvidenceToWire(input)

	assert.Equal(t, "code_quality", string(wire.Subtype))
	assert.Equal(t, "golangci-lint", wire.Source)
	require.NotNil(t, wire.Id)
	assert.Equal(t, "ev-1", *wire.Id)
	require.NotNil(t, wire.Findings)
	require.Len(t, *wire.Findings, 1)
	assert.Equal(t, "varnamelen", (*wire.Findings)[0].RuleId)
	assert.Equal(t, int32(10), (*wire.Findings)[0].Line)
}

func TestEvidenceToWire_CoverageEvidence(t *testing.T) {
	input := evidencedto.Evidence{
		Subtype:     "coverage",
		Source:      "go-test",
		CollectedAt: time.Now().UTC(),
		Coverage: &evidencedto.Coverage{
			TotalLines:   200,
			CoveredLines: 180,
			ByLanguage: []evidencedto.LanguageStats{
				{Language: "go", TotalLines: 200, CoveredLines: 180},
			},
			ByFile: []evidencedto.FileCoverage{
				{FilePath: "main.go", Covered: []int{1, 2, 3}, Uncovered: []int{4}},
			},
		},
	}

	wire := gavelserver.EvidenceToWire(input)

	require.NotNil(t, wire.Coverage)
	assert.Equal(t, int32(200), wire.Coverage.TotalLines)
	assert.Equal(t, int32(180), wire.Coverage.CoveredLines)
	require.NotNil(t, wire.Coverage.ByLanguage)
	require.Len(t, *wire.Coverage.ByLanguage, 1)
	assert.Equal(t, "go", (*wire.Coverage.ByLanguage)[0].Language)
	require.NotNil(t, wire.Coverage.ByFile)
	require.Len(t, *wire.Coverage.ByFile, 1)
	assert.Equal(t, "main.go", (*wire.Coverage.ByFile)[0].FilePath)
	assert.Equal(t, []int32{1, 2, 3}, (*wire.Coverage.ByFile)[0].CoveredLines)
}

func TestEvidenceToWire_ArchitectureEvidence(t *testing.T) {
	input := evidencedto.Evidence{
		Subtype:     "architecture",
		Source:      "archtest",
		CollectedAt: time.Now().UTC(),
		Architecture: &evidencedto.Architecture{
			Violations: []evidencedto.Violation{
				{Rule: "layer-dep", SourcePkg: "domain/a", TargetPkg: "infra/b", Message: "bad import"},
			},
		},
	}

	wire := gavelserver.EvidenceToWire(input)

	require.NotNil(t, wire.Architecture)
	require.Len(t, wire.Architecture.Violations, 1)
	assert.Equal(t, "layer-dep", wire.Architecture.Violations[0].Rule)
	assert.Equal(t, "domain/a", wire.Architecture.Violations[0].SourcePkg)
}

func TestEvidenceToWire_NewCodeCoverage(t *testing.T) {
	input := evidencedto.Evidence{
		Subtype:     "coverage",
		Source:      "go-test",
		CollectedAt: time.Now().UTC(),
		NewCodeCoverage: &evidencedto.NewCodeCoverage{
			CoveredLines:   15,
			CoverableLines: 20,
		},
	}

	wire := gavelserver.EvidenceToWire(input)

	require.NotNil(t, wire.NewCodeCoverage)
	assert.Equal(t, int32(15), wire.NewCodeCoverage.CoveredLines)
	assert.Equal(t, int32(20), wire.NewCodeCoverage.CoverableLines)
}

func TestEvidenceToWire_MinimalEvidence(t *testing.T) {
	input := evidencedto.Evidence{
		Subtype:     "code_quality",
		Source:      "test",
		CollectedAt: time.Now().UTC(),
	}

	wire := gavelserver.EvidenceToWire(input)

	assert.Nil(t, wire.Id)
	assert.Nil(t, wire.Findings)
	assert.Nil(t, wire.Coverage)
	assert.Nil(t, wire.Architecture)
	assert.Nil(t, wire.NewCodeCoverage)
}

func TestListRuns_ReturnsHistory(t *testing.T) {
	cov := 92.3
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "/api/v1/projects/core/casefiles", req.URL.Path)
		assert.Equal(t, "10", req.URL.Query().Get("limit"))

		resp := map[string]any{
			"items": []map[string]any{
				{
					"id":                "00000000-0000-0000-0000-000000000001",
					"project_id":        "00000000-0000-0000-0000-000000000099",
					"commit_sha":        "abc1234",
					"branch":            "main",
					"coverage_percent":  cov,
					"total_findings":    45,
					"new_findings":      2,
					"existing_findings": 40,
					"resolved_findings": 3,
					"verdict_outcome":   "pass",
					"started_at":        "2026-06-14T10:00:00Z",
					"created_at":        "2026-06-14T10:01:00Z",
				},
				{
					"id":                "00000000-0000-0000-0000-000000000002",
					"project_id":        "00000000-0000-0000-0000-000000000099",
					"commit_sha":        "def5678",
					"branch":            "main",
					"total_findings":    47,
					"new_findings":      3,
					"existing_findings": 43,
					"resolved_findings": 1,
					"verdict_outcome":   "fail",
					"started_at":        "2026-06-14T09:00:00Z",
					"created_at":        "2026-06-14T09:01:00Z",
				},
			},
			"next_cursor": nil,
		}
		writer.Header().Set("Content-Type", "application/json")
		require.NoError(t, json.NewEncoder(writer).Encode(resp))
	}))
	defer testSrv.Close()

	apiClient, err := gavelserver.New(testSrv.URL, "test-token")
	require.NoError(t, err)

	entries, err := apiClient.ListRuns(context.Background(), "core", 10)

	require.NoError(t, err)
	require.Len(t, entries, 2)

	assert.Equal(t, "abc1234", entries[0].CommitSHA)
	assert.Equal(t, "main", entries[0].Branch)
	assert.InDelta(t, 92.3, *entries[0].CoveragePercent, 0.01)
	assert.Equal(t, 45, entries[0].TotalFindings)
	assert.Equal(t, 2, entries[0].NewFindings)
	assert.Equal(t, 3, entries[0].ResolvedFindings)
	assert.Equal(t, "pass", entries[0].VerdictOutcome)
	assert.Equal(t, 2026, entries[0].CreatedAt.Year())

	assert.Equal(t, "def5678", entries[1].CommitSHA)
	assert.Nil(t, entries[1].CoveragePercent)
	assert.Equal(t, "fail", entries[1].VerdictOutcome)
}

func TestListRuns_EmptyList(t *testing.T) {
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		resp := map[string]any{"items": []any{}, "next_cursor": nil}
		writer.Header().Set("Content-Type", "application/json")
		require.NoError(t, json.NewEncoder(writer).Encode(resp))
	}))
	defer testSrv.Close()

	apiClient, err := gavelserver.New(testSrv.URL, "test-token")
	require.NoError(t, err)

	entries, err := apiClient.ListRuns(context.Background(), "core", 10)

	require.NoError(t, err)
	assert.Empty(t, entries)
}

func TestListRuns_NotFound(t *testing.T) {
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusNotFound)
		require.NoError(t, json.NewEncoder(writer).Encode(map[string]string{"detail": "not found"}))
	}))
	defer testSrv.Close()

	apiClient, err := gavelserver.New(testSrv.URL, "test-token")
	require.NoError(t, err)

	_, err = apiClient.ListRuns(context.Background(), "nonexistent", 10)

	assert.Error(t, err)
}

func TestListRuns_SendsTheLimit(t *testing.T) {
	var gotLimit string
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		gotLimit = req.URL.Query().Get("limit")
		writer.Header().Set("Content-Type", "application/json")
		require.NoError(t, json.NewEncoder(writer).Encode(map[string]any{"items": []any{}, "next_cursor": nil}))
	}))
	defer testSrv.Close()
	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	_, err = apiClient.ListRuns(context.Background(), "core", 5)

	require.NoError(t, err)
	assert.Equal(t, "5", gotLimit)
}

func TestListRuns_ServerError(t *testing.T) {
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusInternalServerError)
	}))
	defer testSrv.Close()
	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	_, err = apiClient.ListRuns(context.Background(), "core", 10)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "list project casefiles: status 500")
}

func TestListRuns_AnUnreachableServerKeepsTheURLError(t *testing.T) {
	testSrv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	address := testSrv.URL
	testSrv.Close()
	apiClient, err := gavelserver.New(address, "tok")
	require.NoError(t, err)

	_, err = apiClient.ListRuns(context.Background(), "core", 10)

	var urlErr *url.Error
	require.ErrorAs(t, err, &urlErr)
}

func writeBody(t *testing.T, writer http.ResponseWriter, body string) {
	t.Helper()
	_, err := writer.Write([]byte(body))
	assert.NoError(t, err)
}
