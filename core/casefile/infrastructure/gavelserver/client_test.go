package gavelserver_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/listserverruns"
	"github.com/usegavel/gavel/core/casefile/application/preparebaseline"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/infrastructure/gavelserver"
)

var startedAt = time.Date(2026, time.June, 1, 10, 30, 0, 0, time.UTC)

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

func TestIngestEvidence_ARefusalSaysWhy(t *testing.T) {
	srv := jsonServer(t, func(_ *http.Request, _ map[string]any) (int, any) {
		return http.StatusBadRequest, map[string]any{"title": "invalid evidence", "detail": "finding 3 has no fingerprint"}
	})
	defer srv.Close()

	err := clientOf(t, srv).IngestEvidence(context.Background(), "00000000-0000-0000-0000-000000000003", evidencedto.Evidence{Subtype: "code_quality"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "status 400")
	assert.Contains(t, err.Error(), "finding 3 has no fingerprint")
}

func TestFetchBaseline_ReturnsData(t *testing.T) {
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Contains(t, req.URL.Path, "/baseline")
		assert.False(t, req.URL.Query().Has("branch"), "the server answers with the baseline of the default branch of the project")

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

	baseline, err := apiClient.FetchBaseline(context.Background(), "core")

	require.NoError(t, err)
	assert.Equal(t, map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"fp-1", "fp-2"}}, baseline.Fingerprints)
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

	baseline, err := apiClient.FetchBaseline(context.Background(), "core")

	require.NoError(t, err)
	return baseline
}

func TestFetchBaseline_ReadsWhereTheServerSawEachFindingAndViolation(t *testing.T) {
	baseline := fetchBaselineFrom(t, map[string]any{
		"fingerprints":     []string{"fp-1", "fp-2"},
		"architecture_ids": []string{"arch-1"},
		"has_previous":     true,
		"finding_origins": map[string]any{
			"fp-1": map[string]any{"source": "eslint", "file": "frontend/app.ts"},
			"fp-2": map[string]any{"file": "backend/main.go"},
		},
		"violation_origins": map[string]any{"arch-1": map[string]any{"source": "archtest", "directory": "frontend/src"}},
	})

	assert.Equal(t, map[string]preparebaseline.Origin{
		"fp-1": {Source: "eslint", Place: "frontend/app.ts"},
		"fp-2": {Place: "backend/main.go"},
	}, baseline.FindingOrigins)
	assert.Equal(t, map[string]preparebaseline.Origin{"arch-1": {Source: "archtest", Place: "frontend/src"}}, baseline.ViolationOrigins)
}

func TestFetchBaseline_AServerThatSendsNoOriginsLeavesThemUnknown(t *testing.T) {
	baseline := fetchBaselineFrom(t, map[string]any{"fingerprints": []string{"fp-1"}, "architecture_ids": []string{}, "has_previous": true})

	assert.Empty(t, baseline.FindingOrigins)
	assert.Empty(t, baseline.ViolationOrigins)
}

func TestFetchBaseline_FilesTheFingerprintsUnderTheSubtypesTheServerSends(t *testing.T) {
	baseline := fetchBaselineFrom(t, map[string]any{
		"fingerprints": []string{"q1", "s1"}, "fingerprints_by_subtype": map[string][]string{"code_quality": {"q1"}, "sast": {"s1"}, "secrets": {}},
		"architecture_ids": []string{}, "has_previous": true,
	})

	assert.Equal(t, map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: {"s1"}, evidence.SubtypeSecrets: {}}, baseline.Fingerprints)
}

func TestFetchBaseline_AnEmptyObjectOfSubtypesMeansTheServerDoesNotKnowTheFindings(t *testing.T) {
	baseline := fetchBaselineFrom(t, map[string]any{
		"fingerprints": []string{}, "fingerprints_by_subtype": map[string][]string{}, "architecture_ids": []string{"a"}, "has_previous": true,
	})

	assert.Empty(t, baseline.Fingerprints)
}

func TestFetchBaseline_ASubtypeThatIsNotValidIsAnError(t *testing.T) {
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		require.NoError(t, json.NewEncoder(writer).Encode(map[string]any{
			"fingerprints": []string{"x"}, "fingerprints_by_subtype": map[string][]string{"nonsense": {"x"}}, "architecture_ids": []string{}, "has_previous": true,
		}))
	}))
	t.Cleanup(testSrv.Close)
	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	_, err = apiClient.FetchBaseline(context.Background(), "core")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "nonsense")
}

func TestFetchBaseline_ReadsTheCoverageOfTheBaseline(t *testing.T) {
	baseline := fetchBaselineFrom(t, map[string]any{
		"fingerprints": []string{"fp-1"}, "architecture_ids": []string{}, "coverage_percent": 82.5, "has_previous": true,
	})

	require.NotNil(t, baseline.CoveragePercent)
	assert.InDelta(t, 82.5, *baseline.CoveragePercent, 0.001)
}

func TestFetchBaseline_ReadsTheScopeTheCoverageWasMeasuredOver(t *testing.T) {
	baseline := fetchBaselineFrom(t, map[string]any{
		"fingerprints": []string{"fp-1"}, "architecture_ids": []string{}, "coverage_percent": 82.5, "has_previous": true,
		"coverage_scope": map[string]any{"pattern": "//core/...", "excludes": []string{"//core/gen/..."}},
	})

	require.NotNil(t, baseline.CoverageScope)
	assert.Equal(t, "//core/...", baseline.CoverageScope.Pattern)
	assert.Equal(t, []string{"//core/gen/..."}, baseline.CoverageScope.Excludes)
}

func TestFetchBaseline_ABaselineWithoutCoverageHasNone(t *testing.T) {
	for name, resp := range map[string]map[string]any{
		"absent": {"fingerprints": []string{"fp-1"}, "architecture_ids": []string{}, "has_previous": true},
		"null":   {"fingerprints": []string{"fp-1"}, "architecture_ids": []string{}, "coverage_percent": nil, "has_previous": true},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Nil(t, fetchBaselineFrom(t, resp).CoveragePercent)
		})
	}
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
	testSrv := theAPIsNotFound(t)
	defer testSrv.Close()

	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	_, err = apiClient.FetchBaseline(context.Background(), "core")
	require.ErrorIs(t, err, preparebaseline.ErrRemoteBaselineNotFound)
}

func TestFetchBaseline_ANotFoundThatIsNotTheAPIsIsAServerThatCouldNotBeRead(t *testing.T) {
	for name, answer := range notTheAPIsNotFound {
		t.Run(name, func(t *testing.T) {
			testSrv := answeringWith(t, http.StatusNotFound, answer.contentType, answer.body)
			defer testSrv.Close()

			_, err := clientOf(t, testSrv).FetchBaseline(context.Background(), "core")

			require.Error(t, err)
			require.NotErrorIs(t, err, preparebaseline.ErrRemoteBaselineNotFound)
			assert.Contains(t, err.Error(), testSrv.URL+"/api/v1/projects/core/baseline")
		})
	}
}

func TestFetchBaseline_AnythingElseIsNotAMissingBaseline(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusInternalServerError, http.StatusBadGateway} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				writer.WriteHeader(status)
			}))
			defer testSrv.Close()
			apiClient, err := gavelserver.New(testSrv.URL, "tok")
			require.NoError(t, err)

			_, err = apiClient.FetchBaseline(context.Background(), "core")

			require.Error(t, err)
			require.NotErrorIs(t, err, preparebaseline.ErrRemoteBaselineNotFound)
			assert.Contains(t, err.Error(), fmt.Sprintf("status %d", status))
		})
	}
}

func TestFetchBaseline_UnreachableServerIsNotAMissingBaseline(t *testing.T) {
	testSrv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := testSrv.URL
	testSrv.Close()
	apiClient, err := gavelserver.New(url, "tok")
	require.NoError(t, err)

	_, err = apiClient.FetchBaseline(context.Background(), "core")

	require.Error(t, err)
	require.NotErrorIs(t, err, preparebaseline.ErrRemoteBaselineNotFound)
}

func TestFilePleading_SendsTheBranchOfTheRunAndAcceptsBothAnswers(t *testing.T) {
	for _, status := range []int{http.StatusCreated, http.StatusOK} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var sent map[string]any
			testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
				assert.Equal(t, http.MethodPost, req.Method)
				assert.Contains(t, req.URL.Path, "/pleadings")
				require.NoError(t, json.NewDecoder(req.Body).Decode(&sent))
				writer.Header().Set("Content-Type", "application/json")
				writer.WriteHeader(status)
				writeBody(t, writer, `{"pleading_id":"00000000-0000-0000-0000-000000000005"}`)
			}))
			defer testSrv.Close()
			apiClient, err := gavelserver.New(testSrv.URL, "tok")
			require.NoError(t, err)

			err = apiClient.FilePleading(context.Background(), sendtoserver.PleadingFiling{
				Project: "core", Number: 42, Title: "Fix bug", Petitioner: "jorge",
				SourceBranch: "fix/bug", TargetBranch: "main", CommitSHA: "abc123", RunBranch: "fix/bug-run",
			})

			require.NoError(t, err)
			assert.Equal(t, "fix/bug-run", sent["run_branch"])
			assert.Equal(t, "abc123", sent["commit_sha"])
		})
	}
}

func TestFilePleading_RefusesANumberThatDoesNotFitInsteadOfCuttingIt(t *testing.T) {
	called := false
	testSrv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	defer testSrv.Close()
	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	err = apiClient.FilePleading(context.Background(), sendtoserver.PleadingFiling{Project: "core", Number: 4294967303, Title: "Fix"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "4294967303")
	assert.False(t, called, "nothing may be filed over another pull request")
}

func TestIngestEvidence_RefusesALineThatDoesNotFitInsteadOfCuttingIt(t *testing.T) {
	called := false
	testSrv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	defer testSrv.Close()
	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)
	held := evidencedto.Evidence{Subtype: "code_quality", Source: "s", CollectedAt: time.Now().UTC(),
		Findings: []evidencedto.Finding{{Tool: "t", RuleID: "r", Severity: "error", FilePath: "a.go", Line: 1 << 32, Message: "m", FingerprintID: "f"}}}

	err = apiClient.IngestEvidence(context.Background(), "00000000-0000-0000-0000-000000000003", held)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "line")
	assert.False(t, called)
}

func TestAdoptGate_RefusesAThresholdThatDoesNotFitInsteadOfCuttingIt(t *testing.T) {
	called := false
	testSrv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	defer testSrv.Close()
	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)
	gate := sendtoserver.Gate{Rules: []sendtoserver.GateRule{{Subtype: "architecture", Strategy: "max_violations", Thresholds: map[string]float64{"max": 4294967299}}}}

	err = apiClient.AdoptGate(context.Background(), "core", gate)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "max")
	assert.False(t, called)
}

func TestFilePleading_SaysWhyTheServerRefused(t *testing.T) {
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/problem+json")
		writer.WriteHeader(http.StatusConflict)
		writeBody(t, writer, `{"title":"no judged run of commit abc123 on branch feature: send it first"}`)
	}))
	defer testSrv.Close()
	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	err = apiClient.FilePleading(context.Background(), sendtoserver.PleadingFiling{Project: "core", Number: 1, Title: "t", Petitioner: "a", SourceBranch: "b", TargetBranch: "c", CommitSHA: "abc123", RunBranch: "feature"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "status 409")
	assert.Contains(t, err.Error(), "no judged run of commit abc123 on branch feature: send it first")
}

const sourceCaseFile = "660e8400-e29b-41d4-a716-446655440000"

func TestUploadSource_PostsTheFilesToTheCaseFile(t *testing.T) {
	var gotBody map[string]any
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/api/v1/casefiles/"+sourceCaseFile+"/source", req.URL.Path)
		require.NoError(t, json.NewDecoder(req.Body).Decode(&gotBody))
		writer.WriteHeader(http.StatusNoContent)
	}))
	defer testSrv.Close()

	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	_, err = apiClient.UploadSource(context.Background(), sourceCaseFile, []sendtoserver.SourceFile{
		{Path: "main.go", Content: "package main"},
	})

	require.NoError(t, err)
	assert.Equal(t, []any{map[string]any{"path": "main.go", "content": "package main"}}, gotBody["files"])
}

func TestUploadSource_EmptyFilesSkips(t *testing.T) {
	apiClient, err := gavelserver.New("http://unused", "tok")
	require.NoError(t, err)

	_, err = apiClient.UploadSource(context.Background(), sourceCaseFile, nil)
	require.NoError(t, err)
}

func TestUploadSource_RefusesACaseFileThatIsNotAnId(t *testing.T) {
	apiClient, err := gavelserver.New("http://unused", "tok")
	require.NoError(t, err)

	_, err = apiClient.UploadSource(context.Background(), "not-an-id", []sendtoserver.SourceFile{{Path: "x.go", Content: "x"}})

	require.Error(t, err)
}

func TestUploadSource_ServerErrorCarriesTheReasonTheServerGave(t *testing.T) {
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/problem+json")
		writer.WriteHeader(http.StatusRequestEntityTooLarge)
		_, writeErr := writer.Write([]byte(`{"type":"about:blank","title":"request body too large","status":413}`))
		assert.NoError(t, writeErr)
	}))
	defer testSrv.Close()

	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	upload, err := apiClient.UploadSource(context.Background(), sourceCaseFile, []sendtoserver.SourceFile{
		{Path: "x.go", Content: "x"},
	})

	require.NoError(t, err)
	require.Len(t, upload.Failed, 1)
	assert.Equal(t, 1, upload.Failed[0].Files)
	assert.Contains(t, upload.Failed[0].Err.Error(), "413")
	assert.Contains(t, upload.Failed[0].Err.Error(), "request body too large")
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

func TestEvidenceToWire_AFindingKeepsWhereItComesFrom(t *testing.T) {
	input := evidencedto.Evidence{
		Subtype:     "code_quality",
		Source:      "bridge",
		CollectedAt: time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC),
		Findings: []evidencedto.Finding{
			{Tool: "bridge", RuleID: "r", Severity: "error", FilePath: "a.go", Line: 1, Message: "m", FingerprintID: "fp-1", Provenance: "bridge"},
			{Tool: "lint", RuleID: "r", Severity: "error", FilePath: "b.go", Line: 1, Message: "m", FingerprintID: "fp-2", Provenance: "catalog"},
			{Tool: "lint", RuleID: "r", Severity: "error", FilePath: "c.go", Line: 1, Message: "m", FingerprintID: "fp-3"},
		},
	}

	wire := gavelserver.EvidenceToWire(input)

	require.NotNil(t, wire.Findings)
	require.Len(t, *wire.Findings, 3)
	require.NotNil(t, (*wire.Findings)[0].Provenance)
	assert.Equal(t, "bridge", string(*(*wire.Findings)[0].Provenance))
	require.NotNil(t, (*wire.Findings)[1].Provenance)
	assert.Equal(t, "catalog", string(*(*wire.Findings)[1].Provenance))
	assert.Nil(t, (*wire.Findings)[2].Provenance)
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
	totalLines, _ := wire.Coverage.TotalLines.Get()
	coveredLines, _ := wire.Coverage.CoveredLines.Get()
	assert.Equal(t, int32(200), totalLines)
	assert.Equal(t, int32(180), coveredLines)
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

func TestEvidenceToWire_CoverageCarriesTheFilesWithoutAnyTest(t *testing.T) {
	input := evidencedto.Evidence{
		Subtype:     "coverage",
		Source:      "bazel",
		CollectedAt: time.Now().UTC(),
		Coverage:    &evidencedto.Coverage{TotalLines: 10, CoveredLines: 5, UntestedFiles: []string{"cmd/main.go", "b.go"}},
	}

	wire := gavelserver.EvidenceToWire(input)

	require.NotNil(t, wire.Coverage)
	require.NotNil(t, wire.Coverage.UntestedFiles)
	assert.Equal(t, []string{"cmd/main.go", "b.go"}, *wire.Coverage.UntestedFiles)
}

func TestEvidenceToWire_CoverageWithEveryFileTestedOmitsTheFileList(t *testing.T) {
	input := evidencedto.Evidence{
		Subtype:     "coverage",
		Source:      "bazel",
		CollectedAt: time.Now().UTC(),
		Coverage:    &evidencedto.Coverage{TotalLines: 10, CoveredLines: 5},
	}

	wire := gavelserver.EvidenceToWire(input)

	require.NotNil(t, wire.Coverage)
	assert.Nil(t, wire.Coverage.UntestedFiles)
}

func TestEvidenceToWire_NewCodeCoverage(t *testing.T) {
	input := evidencedto.Evidence{
		Subtype:     "coverage",
		Source:      "go-test",
		CollectedAt: time.Now().UTC(),
		NewCodeCoverage: &evidencedto.NewCodeCoverage{
			CoveredLines:    15,
			CoverableLines:  20,
			UnmeasuredFiles: []string{"core/a.go", "core/b.go"},
		},
	}

	wire := gavelserver.EvidenceToWire(input)

	require.NotNil(t, wire.NewCodeCoverage)
	newCovered, _ := wire.NewCodeCoverage.CoveredLines.Get()
	coverable, _ := wire.NewCodeCoverage.CoverableLines.Get()
	assert.Equal(t, int32(15), newCovered)
	assert.Equal(t, int32(20), coverable)
	require.NotNil(t, wire.NewCodeCoverage.UnmeasuredFiles)
	assert.Equal(t, []string{"core/a.go", "core/b.go"}, *wire.NewCodeCoverage.UnmeasuredFiles)
}

func TestEvidenceToWire_NewCodeCoverageSendsTheFilesNoTestCovers(t *testing.T) {
	input := evidencedto.Evidence{
		Subtype:     "new_code_coverage",
		Source:      "gavel",
		CollectedAt: time.Now().UTC(),
		NewCodeCoverage: &evidencedto.NewCodeCoverage{
			CoveredLines:   1,
			CoverableLines: 3,
			UncoveredFiles: []string{"core/a.go"},
		},
	}

	wire := gavelserver.EvidenceToWire(input)

	require.NotNil(t, wire.NewCodeCoverage)
	require.NotNil(t, wire.NewCodeCoverage.UncoveredFiles)
	assert.Equal(t, []string{"core/a.go"}, *wire.NewCodeCoverage.UncoveredFiles)
}

func TestEvidenceToWire_NewCodeCoverageWithEverythingMeasuredOmitsTheFileList(t *testing.T) {
	input := evidencedto.Evidence{
		Subtype:         "new_code_coverage",
		Source:          "gavel",
		CollectedAt:     time.Now().UTC(),
		NewCodeCoverage: &evidencedto.NewCodeCoverage{CoveredLines: 1, CoverableLines: 1},
	}

	wire := gavelserver.EvidenceToWire(input)

	require.NotNil(t, wire.NewCodeCoverage)
	assert.Nil(t, wire.NewCodeCoverage.UnmeasuredFiles)
	assert.Nil(t, wire.NewCodeCoverage.UncoveredFiles)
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
					"judged_by_gate":    true,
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

	entries, err := apiClient.ListRuns(context.Background(), "core", "", 10)

	require.NoError(t, err)
	require.Len(t, entries, 2)

	assert.Equal(t, "abc1234", entries[0].CommitSHA)
	assert.Equal(t, "main", entries[0].Branch)
	assert.InDelta(t, 92.3, *entries[0].CoveragePercent, 0.01)
	require.NotNil(t, entries[0].TotalFindings)
	assert.Equal(t, 45, *entries[0].TotalFindings)
	assert.Equal(t, 2, entries[0].NewFindings)
	assert.Equal(t, 3, entries[0].ResolvedFindings)
	assert.Equal(t, "pass", entries[0].VerdictOutcome)
	assert.True(t, entries[0].JudgedByGate)
	assert.False(t, entries[1].JudgedByGate)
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

	entries, err := apiClient.ListRuns(context.Background(), "core", "", 10)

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

	_, err = apiClient.ListRuns(context.Background(), "nonexistent", "", 10)

	assert.Error(t, err)
}

func TestListRuns_AForbiddenAnswerIsTheForbiddenFailure(t *testing.T) {
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/problem+json")
		writer.WriteHeader(http.StatusForbidden)
		require.NoError(t, json.NewEncoder(writer).Encode(map[string]string{"title": "Forbidden", "detail": "missing scope: read"}))
	}))
	defer testSrv.Close()
	apiClient, err := gavelserver.New(testSrv.URL, "test-token")
	require.NoError(t, err)

	_, err = apiClient.ListRuns(context.Background(), "core", "", 10)

	require.ErrorIs(t, err, listserverruns.ErrForbidden)
	assert.Contains(t, err.Error(), "missing scope: read")
}

type refusalSeen interface {
	error
	Status() int
	Reason() string
	MissingPermission() bool
}

func TestRefusal_IsTypedWithTheStatusTheReasonAndWhetherAPermissionIsMissing(t *testing.T) {
	cases := map[string]struct {
		status  int
		body    map[string]any
		reason  string
		missing bool
	}{
		"a permission the token lacks": {http.StatusForbidden, map[string]any{"title": "Forbidden", "detail": "this token may not read the casefiles of a project: it has only the project_sync scope", "missing_permission": true}, "this token may not read the casefiles of a project: it has only the project_sync scope", true},
		"a password to change":         {http.StatusForbidden, map[string]any{"title": "Forbidden", "detail": "the password must be changed before anything else"}, "the password must be changed before anything else", false},
		"a conflict":                   {http.StatusConflict, map[string]any{"title": "no judged run of commit abc123: send it first"}, "no judged run of commit abc123: send it first", false},
	}
	for name, each := range cases {
		t.Run(name, func(t *testing.T) {
			srv := jsonServer(t, func(_ *http.Request, _ map[string]any) (int, any) { return each.status, each.body })
			defer srv.Close()

			err := clientOf(t, srv).FilePleading(context.Background(), sendtoserver.PleadingFiling{Project: "core", Number: 1, Title: "t", Petitioner: "a", SourceBranch: "b", TargetBranch: "c", CommitSHA: "abc123", RunBranch: "feature"})

			var refused refusalSeen
			require.ErrorAs(t, err, &refused)
			assert.Equal(t, each.status, refused.Status())
			assert.Equal(t, each.reason, refused.Reason())
			assert.Equal(t, each.missing, refused.MissingPermission())
		})
	}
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

	_, err = apiClient.ListRuns(context.Background(), "core", "", 5)

	require.NoError(t, err)
	assert.Equal(t, "5", gotLimit)
}

func TestListRuns_AsksOnlyForTheBranchItWasGiven(t *testing.T) {
	var query url.Values
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		query = req.URL.Query()
		writer.Header().Set("Content-Type", "application/json")
		require.NoError(t, json.NewEncoder(writer).Encode(map[string]any{"items": []any{}, "next_cursor": nil}))
	}))
	defer testSrv.Close()
	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	_, err = apiClient.ListRuns(context.Background(), "core", "release/1.0", 5)

	require.NoError(t, err)
	assert.Equal(t, "release/1.0", query.Get("branch"))
}

func TestListRuns_AsksForEveryBranchWhenNoneIsGiven(t *testing.T) {
	var query url.Values
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		query = req.URL.Query()
		writer.Header().Set("Content-Type", "application/json")
		require.NoError(t, json.NewEncoder(writer).Encode(map[string]any{"items": []any{}, "next_cursor": nil}))
	}))
	defer testSrv.Close()
	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	_, err = apiClient.ListRuns(context.Background(), "core", "", 5)

	require.NoError(t, err)
	assert.False(t, query.Has("branch"))
}

func TestListRuns_AsksOnlyForTheRunsThatAreTheStateOfTheProject(t *testing.T) {
	var query url.Values
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		query = req.URL.Query()
		writer.Header().Set("Content-Type", "application/json")
		require.NoError(t, json.NewEncoder(writer).Encode(map[string]any{"items": []any{}, "next_cursor": nil}))
	}))
	defer testSrv.Close()
	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	_, err = apiClient.ListRuns(context.Background(), "core", "main", 5)

	require.NoError(t, err)
	assert.Equal(t, "true", query.Get("only_state"))
}

func TestDefaultBranch_IsTheOneTheServerHasForTheProject(t *testing.T) {
	srv := jsonServer(t, func(req *http.Request, _ map[string]any) (int, any) {
		assert.Equal(t, "/api/v1/projects/core", req.URL.Path)
		return http.StatusOK, projectPayload("00000000-0000-0000-0000-000000000001", "master")
	})
	defer srv.Close()

	branch, err := clientOf(t, srv).DefaultBranch(context.Background(), "core")

	require.NoError(t, err)
	assert.Equal(t, "master", branch)
}

func TestDefaultBranch_AForbiddenAnswerIsTheForbiddenFailure(t *testing.T) {
	srv := jsonServer(t, func(_ *http.Request, _ map[string]any) (int, any) {
		return http.StatusForbidden, map[string]any{"title": "no"}
	})
	defer srv.Close()

	_, err := clientOf(t, srv).DefaultBranch(context.Background(), "core")

	require.ErrorIs(t, err, listserverruns.ErrForbidden)
}

func TestDefaultBranch_AMissingProjectIsAFailureNamingIt(t *testing.T) {
	srv := theAPIsNotFound(t)
	defer srv.Close()

	_, err := clientOf(t, srv).DefaultBranch(context.Background(), "missing")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "missing")
	assert.Contains(t, err.Error(), "404")
}

func TestDefaultBranch_AMissingProjectIsTheProjectTheServerDoesNotKnow(t *testing.T) {
	srv := theAPIsNotFound(t)
	defer srv.Close()

	_, err := clientOf(t, srv).DefaultBranch(context.Background(), "missing")

	require.ErrorIs(t, err, preparebaseline.ErrRemoteProjectNotFound)
}

func TestDefaultBranch_ANotFoundThatIsNotTheAPIsIsAServerThatCouldNotBeRead(t *testing.T) {
	for name, answer := range notTheAPIsNotFound {
		t.Run(name, func(t *testing.T) {
			srv := answeringWith(t, http.StatusNotFound, answer.contentType, answer.body)
			defer srv.Close()

			_, err := clientOf(t, srv).DefaultBranch(context.Background(), "core")

			require.Error(t, err)
			require.NotErrorIs(t, err, preparebaseline.ErrRemoteProjectNotFound)
			assert.Contains(t, err.Error(), srv.URL+"/api/v1/projects/core")
		})
	}
}

func TestDefaultBranch_AnythingElseIsNotAMissingProject(t *testing.T) {
	srv := jsonServer(t, func(_ *http.Request, _ map[string]any) (int, any) {
		return http.StatusBadGateway, map[string]any{"title": "down"}
	})
	defer srv.Close()

	_, err := clientOf(t, srv).DefaultBranch(context.Background(), "core")

	require.Error(t, err)
	require.NotErrorIs(t, err, preparebaseline.ErrRemoteProjectNotFound)
}

func TestListRuns_ServerError(t *testing.T) {
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusInternalServerError)
	}))
	defer testSrv.Close()
	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	_, err = apiClient.ListRuns(context.Background(), "core", "", 10)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "list project casefiles: status 500")
}

func TestListRuns_AnUnreachableServerKeepsTheURLError(t *testing.T) {
	testSrv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	address := testSrv.URL
	testSrv.Close()
	apiClient, err := gavelserver.New(address, "tok")
	require.NoError(t, err)

	_, err = apiClient.ListRuns(context.Background(), "core", "", 10)

	var urlErr *url.Error
	require.ErrorAs(t, err, &urlErr)
}

func writeBody(t *testing.T, writer http.ResponseWriter, body string) {
	t.Helper()
	_, err := writer.Write([]byte(body))
	assert.NoError(t, err)
}

func jsonServer(t *testing.T, handle func(req *http.Request, body map[string]any) (int, any)) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		var body map[string]any
		if req.Body != nil && req.Method != http.MethodGet {
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				body = nil
			}
		}
		status, payload := handle(req, body)
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(status)
		require.NoError(t, json.NewEncoder(writer).Encode(payload))
	}))
}

const problemJSON = "application/problem+json"

func answeringWith(t *testing.T, status int, contentType, body string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		if contentType != "" {
			writer.Header().Set("Content-Type", contentType)
		}
		writer.WriteHeader(status)
		writeBody(t, writer, body)
	}))
}

func theAPIsNotFound(t *testing.T) *httptest.Server {
	t.Helper()
	return answeringWith(t, http.StatusNotFound, problemJSON, `{"type":"about:blank","title":"not found","status":404}`)
}

var notTheAPIsNotFound = map[string]struct{ contentType, body string }{
	"an ingress page":         {"text/html", "<html>404 page not found</html>"},
	"plain text":              {"text/plain", "404 page not found"},
	"json that is no problem": {"application/json", `{"message":"no route"}`},
	"no content type":         {"", `{"title":"not found","status":404}`},
}

func TestFindProject_TheProblemTheServerGeneratesForAMissingProjectMeansNotThere(t *testing.T) {
	srv := answeringWith(t, http.StatusNotFound, "application/json", `{"type":"about:blank","title":"Not Found","status":404,"detail":"project not found"}`)
	defer srv.Close()

	_, err := clientOf(t, srv).FindProject(context.Background(), "nonexistent")

	require.ErrorIs(t, err, sendtoserver.ErrProjectNotFound)
}

func clientOf(t *testing.T, srv *httptest.Server) *gavelserver.Client {
	t.Helper()
	apiClient, err := gavelserver.New(srv.URL, "tok")
	require.NoError(t, err)
	return apiClient
}

func projectPayload(id, defaultBranch string, rules ...map[string]any) map[string]any {
	return map[string]any{
		"id": id, "key": "core", "name": "Core", "default_branch": defaultBranch, "languages": []string{},
		"created_at": "2026-01-01T00:00:00Z", "quality_gate_rules": rules, "quality_gate_decided": false, "severity_counts": map[string]any{},
		"latest_verdict": "none", "target_pattern": "//...", "total_findings": 0,
	}
}

func TestFindProject_ReturnsTheProjectWithItsDefaultBranchAndGate(t *testing.T) {
	srv := jsonServer(t, func(req *http.Request, _ map[string]any) (int, any) {
		assert.Equal(t, "/api/v1/projects/core", req.URL.Path)
		return http.StatusOK, projectPayload("00000000-0000-0000-0000-000000000001", "master", map[string]any{"subtype": "coverage", "strategy_type": "min_percentage"})
	})
	defer srv.Close()

	project, err := clientOf(t, srv).FindProject(context.Background(), "core")

	require.NoError(t, err)
	assert.Equal(t, sendtoserver.ProjectInfo{ID: "00000000-0000-0000-0000-000000000001", DefaultBranch: "master", HasGate: true}, project)
}

func TestFindProject_ReportsAGateEmptiedOnPurposeAsDecided(t *testing.T) {
	srv := jsonServer(t, func(_ *http.Request, _ map[string]any) (int, any) {
		payload := projectPayload("00000000-0000-0000-0000-000000000001", "main")
		payload["quality_gate_decided"] = true
		return http.StatusOK, payload
	})
	defer srv.Close()

	project, err := clientOf(t, srv).FindProject(context.Background(), "core")

	require.NoError(t, err)
	assert.True(t, project.HasGate)
}

func TestFindProject_ReportsAProjectWithoutRulesAsWithoutGate(t *testing.T) {
	srv := jsonServer(t, func(_ *http.Request, _ map[string]any) (int, any) {
		return http.StatusOK, projectPayload("00000000-0000-0000-0000-000000000001", "main")
	})
	defer srv.Close()

	project, err := clientOf(t, srv).FindProject(context.Background(), "core")

	require.NoError(t, err)
	assert.False(t, project.HasGate)
}

func TestFindProject_ANotFoundThatIsNotTheAPIsIsAServerThatCouldNotBeRead(t *testing.T) {
	for name, answer := range notTheAPIsNotFound {
		t.Run(name, func(t *testing.T) {
			srv := answeringWith(t, http.StatusNotFound, answer.contentType, answer.body)
			defer srv.Close()

			_, err := clientOf(t, srv).FindProject(context.Background(), "core")

			require.Error(t, err)
			require.NotErrorIs(t, err, sendtoserver.ErrProjectNotFound)
			assert.Contains(t, err.Error(), srv.URL+"/api/v1/projects/core")
		})
	}
}

func TestFindProject_ASingle404MeansTheProjectDoesNotExist(t *testing.T) {
	srv := theAPIsNotFound(t)
	defer srv.Close()

	_, err := clientOf(t, srv).FindProject(context.Background(), "missing")

	require.ErrorIs(t, err, sendtoserver.ErrProjectNotFound)
}

func TestFindProject_AnyOtherStatusIsAFailureNotAMissingProject(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusInternalServerError} {
		srv := jsonServer(t, func(_ *http.Request, _ map[string]any) (int, any) {
			return status, map[string]any{"title": "no"}
		})

		_, err := clientOf(t, srv).FindProject(context.Background(), "core")
		srv.Close()

		require.Error(t, err)
		require.NotErrorIs(t, err, sendtoserver.ErrProjectNotFound)
		assert.Contains(t, err.Error(), fmt.Sprint(status))
	}
}

func TestCreateProject_SendsTheDefaultBranchAndReturnsTheCreatedProject(t *testing.T) {
	var posted map[string]any
	srv := jsonServer(t, func(req *http.Request, body map[string]any) (int, any) {
		if req.Method == http.MethodPost {
			posted = body
			return http.StatusCreated, map[string]any{"project_id": "00000000-0000-0000-0000-000000000002"}
		}
		return http.StatusOK, projectPayload("00000000-0000-0000-0000-000000000002", "master")
	})
	defer srv.Close()

	project, err := clientOf(t, srv).CreateProject(context.Background(), "new-proj", "New Project", "//new/...", "master")

	require.NoError(t, err)
	assert.Equal(t, "00000000-0000-0000-0000-000000000002", project.ID)
	assert.Equal(t, "master", posted["default_branch"])
	assert.Equal(t, "//new/...", posted["target_pattern"])
}

func TestCreateProject_OmitsTheDefaultBranchWhenNoneIsGiven(t *testing.T) {
	var posted map[string]any
	srv := jsonServer(t, func(req *http.Request, body map[string]any) (int, any) {
		if req.Method == http.MethodPost {
			posted = body
			return http.StatusCreated, map[string]any{"project_id": "00000000-0000-0000-0000-000000000002"}
		}
		return http.StatusOK, projectPayload("00000000-0000-0000-0000-000000000002", "main")
	})
	defer srv.Close()

	_, err := clientOf(t, srv).CreateProject(context.Background(), "p", "p", "//...", "")

	require.NoError(t, err)
	assert.NotContains(t, posted, "default_branch")
}

func TestCreateProject_OmitsTheTargetPatternWhenNoneIsGiven(t *testing.T) {
	var posted map[string]any
	srv := jsonServer(t, func(req *http.Request, body map[string]any) (int, any) {
		if req.Method == http.MethodPost {
			posted = body
			return http.StatusCreated, map[string]any{"project_id": "00000000-0000-0000-0000-000000000002"}
		}
		return http.StatusOK, projectPayload("00000000-0000-0000-0000-000000000002", "main")
	})
	defer srv.Close()

	_, err := clientOf(t, srv).CreateProject(context.Background(), "p", "p", "", "")

	require.NoError(t, err)
	assert.NotContains(t, posted, "target_pattern")
}

func TestCreateProject_ServerError(t *testing.T) {
	srv := jsonServer(t, func(_ *http.Request, _ map[string]any) (int, any) {
		return http.StatusInternalServerError, map[string]any{"title": "internal"}
	})
	defer srv.Close()

	_, err := clientOf(t, srv).CreateProject(context.Background(), "x", "X", "//x/...", "")

	assert.Error(t, err)
}

func TestCreateProject_AConflictMeansTheProjectAlreadyExists(t *testing.T) {
	srv := jsonServer(t, func(_ *http.Request, _ map[string]any) (int, any) {
		return http.StatusConflict, map[string]any{"title": "exists"}
	})
	defer srv.Close()

	_, err := clientOf(t, srv).CreateProject(context.Background(), "x", "X", "//x/...", "")

	require.ErrorIs(t, err, sendtoserver.ErrProjectAlreadyExists)
}

func TestCreateProject_AForbiddenAnswerIsReportedAsSuch(t *testing.T) {
	srv := jsonServer(t, func(_ *http.Request, _ map[string]any) (int, any) {
		return http.StatusForbidden, map[string]any{"title": "no"}
	})
	defer srv.Close()

	_, err := clientOf(t, srv).CreateProject(context.Background(), "x", "X", "//x/...", "")

	require.ErrorIs(t, err, sendtoserver.ErrForbidden)
}

func TestAdoptGate_AForbiddenAnswerIsReportedAsSuch(t *testing.T) {
	srv := jsonServer(t, func(_ *http.Request, _ map[string]any) (int, any) {
		return http.StatusForbidden, map[string]any{"title": "no"}
	})
	defer srv.Close()

	err := clientOf(t, srv).AdoptGate(context.Background(), "core", sendtoserver.Gate{Rules: []sendtoserver.GateRule{{Subtype: "secrets", Strategy: "zero_tolerance"}}})

	require.ErrorIs(t, err, sendtoserver.ErrForbidden)
}

func TestErrorsDoNotNameTheStepTheHandlerAlreadyNames(t *testing.T) {
	srv := jsonServer(t, func(_ *http.Request, _ map[string]any) (int, any) {
		return http.StatusInternalServerError, map[string]any{"title": "boom"}
	})
	down := clientOf(t, srv)
	srv.Close()
	caseFile := "00000000-0000-0000-0000-000000000003"
	ctx := context.Background()
	gate := sendtoserver.Gate{Rules: []sendtoserver.GateRule{{Subtype: "secrets", Strategy: "zero_tolerance"}}}
	failures := map[string]error{}
	_, failures["fetch project"] = down.FindProject(ctx, "core")
	_, failures["create project"] = down.CreateProject(ctx, "x", "X", "//x/...", "")
	failures["set quality gate"] = down.AdoptGate(ctx, "core", gate)
	_, failures["open case file"] = down.OpenCaseFile(ctx, caseFile, "abc", "main", startedAt, false, nil)
	failures["ingest evidence"] = down.IngestEvidence(ctx, caseFile, evidencedto.Evidence{Subtype: "coverage"})
	_, failures["finalize"] = down.Finalize(ctx, caseFile, sendtoserver.Report{Tests: "passed"})

	for step, err := range failures {
		require.Error(t, err, step)
		assert.NotContains(t, err.Error(), step+":", step)
	}
}

func TestAdoptGate_PostsTheCompleteRules(t *testing.T) {
	var posted map[string]any
	srv := jsonServer(t, func(req *http.Request, body map[string]any) (int, any) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/api/v1/projects/core/quality-gate", req.URL.Path)
		posted = body
		return http.StatusCreated, map[string]any{}
	})
	defer srv.Close()
	minResolved := 2
	minDelta := -1.5
	gate := sendtoserver.Gate{Rules: []sendtoserver.GateRule{
		{Subtype: "code_quality", Strategy: "count_by_severity", Thresholds: map[string]float64{"maxError": 0, "maxWarning": 500, "maxNote": 500}, MinResolved: &minResolved},
		{Subtype: "coverage", Strategy: "min_percentage", Thresholds: map[string]float64{"min": 80}, MinDelta: &minDelta},
		{Subtype: "license", Strategy: "forbidden_list", Forbidden: []string{"GPL-3.0"}},
		{Subtype: "architecture", Strategy: "max_violations", Thresholds: map[string]float64{"max": 3}},
		{Subtype: "new_code_coverage", Strategy: "min_new_code_coverage", Thresholds: map[string]float64{"min": 70}},
		{Subtype: "secrets", Strategy: "zero_tolerance"},
	}}

	err := clientOf(t, srv).AdoptGate(context.Background(), "core", gate)

	require.NoError(t, err)
	raw, err := json.Marshal(posted)
	require.NoError(t, err)
	assert.JSONEq(t, `{"rules":[
		{"subtype":"code_quality","min_resolved":2,"strategy":{"type":"count_by_severity","count_by_severity":{"max_error":0,"max_warning":500,"max_note":500}}},
		{"subtype":"coverage","min_delta":-1.5,"strategy":{"type":"min_percentage","min_percentage":{"min":80}}},
		{"subtype":"license","strategy":{"type":"forbidden_list","forbidden_list":{"forbidden":["GPL-3.0"]}}},
		{"subtype":"architecture","strategy":{"type":"max_violations","max_violations":{"max":3}}},
		{"subtype":"new_code_coverage","strategy":{"type":"min_new_code_coverage","min_new_code_coverage":{"min":70}}},
		{"subtype":"secrets","strategy":{"type":"zero_tolerance"}}]}`, string(raw))
}

func TestAdoptGate_AConflictMeansTheGateAlreadyExists(t *testing.T) {
	srv := jsonServer(t, func(_ *http.Request, _ map[string]any) (int, any) {
		return http.StatusConflict, map[string]any{"title": "already set"}
	})
	defer srv.Close()

	err := clientOf(t, srv).AdoptGate(context.Background(), "core", sendtoserver.Gate{Rules: []sendtoserver.GateRule{{Subtype: "secrets", Strategy: "zero_tolerance"}}})

	require.ErrorIs(t, err, sendtoserver.ErrGateAlreadySet)
}

func TestAdoptGate_ServerError(t *testing.T) {
	srv := jsonServer(t, func(_ *http.Request, _ map[string]any) (int, any) {
		return http.StatusForbidden, map[string]any{"title": "no"}
	})
	defer srv.Close()

	err := clientOf(t, srv).AdoptGate(context.Background(), "core", sendtoserver.Gate{Rules: []sendtoserver.GateRule{{Subtype: "secrets", Strategy: "zero_tolerance"}}})

	require.Error(t, err)
	require.NotErrorIs(t, err, sendtoserver.ErrGateAlreadySet)
	assert.Contains(t, err.Error(), "403")
}

func TestOpenCaseFile_ReturnsIDAndSendsTheFreshEvaluationFlag(t *testing.T) {
	for _, fresh := range []bool{false, true} {
		var posted map[string]any
		srv := jsonServer(t, func(req *http.Request, body map[string]any) (int, any) {
			assert.Equal(t, "/api/v1/casefiles", req.URL.Path)
			posted = body
			return http.StatusCreated, map[string]any{"case_file_id": "00000000-0000-0000-0000-000000000003"}
		})

		caseFileID, err := clientOf(t, srv).OpenCaseFile(context.Background(), "00000000-0000-0000-0000-000000000099", "abc123", "main", startedAt, fresh, nil)
		srv.Close()

		require.NoError(t, err)
		assert.Equal(t, "00000000-0000-0000-0000-000000000003", caseFileID)
		assert.Equal(t, fresh, posted["fresh_evaluation"])
	}
}

func TestOpenCaseFile_SendsWhenTheAnalysisStarted(t *testing.T) {
	var posted map[string]any
	srv := jsonServer(t, func(_ *http.Request, body map[string]any) (int, any) {
		posted = body
		return http.StatusCreated, map[string]any{"case_file_id": "00000000-0000-0000-0000-000000000003"}
	})
	defer srv.Close()

	_, err := clientOf(t, srv).OpenCaseFile(context.Background(), "00000000-0000-0000-0000-000000000099", "abc123", "main", startedAt, false, nil)

	require.NoError(t, err)
	assert.Equal(t, "2026-06-01T10:30:00Z", posted["started_at"])
}

func TestOpenCaseFile_SendsTheScopeTheRunLookedAt(t *testing.T) {
	var posted map[string]any
	srv := jsonServer(t, func(_ *http.Request, body map[string]any) (int, any) {
		posted = body
		return http.StatusCreated, map[string]any{"case_file_id": "00000000-0000-0000-0000-000000000003"}
	})
	defer srv.Close()
	scope := &sendtoserver.RunScope{Pattern: "//backend/...", Excludes: []string{"//backend/legacy/..."}}

	_, err := clientOf(t, srv).OpenCaseFile(context.Background(), "00000000-0000-0000-0000-000000000099", "abc123", "main", startedAt, false, scope)

	require.NoError(t, err)
	assert.Equal(t, map[string]any{"pattern": "//backend/...", "excludes": []any{"//backend/legacy/..."}}, posted["scope"])
}

func TestOpenCaseFile_WithoutAScopeSendsNone(t *testing.T) {
	var posted map[string]any
	srv := jsonServer(t, func(_ *http.Request, body map[string]any) (int, any) {
		posted = body
		return http.StatusCreated, map[string]any{"case_file_id": "00000000-0000-0000-0000-000000000003"}
	})
	defer srv.Close()

	_, err := clientOf(t, srv).OpenCaseFile(context.Background(), "00000000-0000-0000-0000-000000000099", "abc123", "main", startedAt, false, nil)

	require.NoError(t, err)
	assert.NotContains(t, posted, "scope")
}

func TestOpenCaseFile_ServerRejects(t *testing.T) {
	srv := jsonServer(t, func(_ *http.Request, _ map[string]any) (int, any) {
		return http.StatusBadRequest, map[string]any{"title": "bad"}
	})
	defer srv.Close()

	_, err := clientOf(t, srv).OpenCaseFile(context.Background(), "00000000-0000-0000-0000-000000000099", "abc", "main", startedAt, false, nil)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "400")
}

func TestFinalize_SendsWhatWasReportedAndReturnsTheServersJudgement(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	measured := 92.5
	var posted map[string]any
	srv := jsonServer(t, func(req *http.Request, body map[string]any) (int, any) {
		assert.Contains(t, req.URL.Path, "/finalize")
		posted = body
		return http.StatusOK, map[string]any{
			"case_file_id": "00000000-0000-0000-0000-000000000003",
			"verdict": map[string]any{
				"outcome": "fail", "evaluated_at": now.Format(time.RFC3339),
				"rulings": []any{map[string]any{"subtype": "coverage", "passed": false, "detail": "70% (min 80%)", "state": "failed"}},
			},
			"counters": map[string]any{
				"findings_count": 10, "coverage_percent": 92.5, "new_count": 2,
				"existing_count": 7, "resolved_count": 1, "has_tracking": true,
			},
		}
	})
	defer srv.Close()

	judgement, err := clientOf(t, srv).Finalize(context.Background(), "00000000-0000-0000-0000-000000000003",
		sendtoserver.Report{Tests: "failed", FailedTests: []string{"//core:a_test"}, CoverageGap: "tests_failed", NewCodeGap: true})

	require.NoError(t, err)
	assert.Equal(t, map[string]any{"tests": "failed", "failed_tests": []any{"//core:a_test"}, "coverage_gap": "tests_failed", "new_code_gap": true}, posted)
	assert.Equal(t, sendtoserver.Judgement{
		Verdict: sendtoserver.Verdict{
			Outcome: "fail", EvaluatedAt: now,
			Rulings: []sendtoserver.Ruling{{Subtype: "coverage", Passed: false, Detail: "70% (min 80%)", State: "failed"}},
		},
		Counters: sendtoserver.Counters{FindingsCount: 10, CoveragePercent: &measured, NewCount: 2, ExistingCount: 7, ResolvedCount: 1, HasTracking: true},
	}, judgement)
}

func TestFinalize_KeepsWhatTheServerSaysOfWhetherARulingFailedForWhatIsNew(t *testing.T) {
	srv := jsonServer(t, func(_ *http.Request, _ map[string]any) (int, any) {
		return http.StatusOK, map[string]any{
			"case_file_id": "00000000-0000-0000-0000-000000000003",
			"verdict": map[string]any{
				"outcome": "fail", "evaluated_at": "2026-01-01T00:00:00Z",
				"rulings": []any{
					map[string]any{"subtype": "code_quality", "passed": false, "detail": "d", "failed_for_what_is_new": true},
					map[string]any{"subtype": "coverage", "passed": false, "detail": "d", "failed_for_what_is_new": false},
					map[string]any{"subtype": "tests", "passed": false, "detail": "d"},
				},
			},
			"counters": map[string]any{},
		}
	})
	defer srv.Close()

	judgement, err := clientOf(t, srv).Finalize(context.Background(), "00000000-0000-0000-0000-000000000003", sendtoserver.Report{Tests: "passed"})

	require.NoError(t, err)
	rulings := judgement.Verdict.Rulings
	require.Len(t, rulings, 3)
	require.NotNil(t, rulings[0].FailedForWhatIsNew)
	assert.True(t, *rulings[0].FailedForWhatIsNew)
	require.NotNil(t, rulings[1].FailedForWhatIsNew)
	assert.False(t, *rulings[1].FailedForWhatIsNew)
	assert.Nil(t, rulings[2].FailedForWhatIsNew, "an older server does not say it")
}

func TestFinalize_RefusesAnOutcomeThisVersionDoesNotKnow(t *testing.T) {
	srv := jsonServer(t, func(_ *http.Request, _ map[string]any) (int, any) {
		return http.StatusOK, map[string]any{
			"case_file_id": "00000000-0000-0000-0000-000000000003",
			"verdict":      map[string]any{"outcome": "warning", "evaluated_at": "2026-01-01T00:00:00Z"},
			"counters":     map[string]any{},
		}
	})
	defer srv.Close()

	_, err := clientOf(t, srv).Finalize(context.Background(), "00000000-0000-0000-0000-000000000003", sendtoserver.Report{Tests: "passed"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), `"warning"`)
	assert.Contains(t, err.Error(), "update the CLI")
}

func TestFinalize_OmitsTheGapsThatWereNotReported(t *testing.T) {
	var posted map[string]any
	srv := jsonServer(t, func(_ *http.Request, body map[string]any) (int, any) {
		posted = body
		return http.StatusOK, map[string]any{
			"case_file_id": "00000000-0000-0000-0000-000000000003",
			"verdict":      map[string]any{"outcome": "pass", "evaluated_at": "2026-01-01T00:00:00Z"},
			"counters":     map[string]any{},
		}
	})
	defer srv.Close()

	_, err := clientOf(t, srv).Finalize(context.Background(), "00000000-0000-0000-0000-000000000003", sendtoserver.Report{Tests: "passed"})

	require.NoError(t, err)
	assert.Equal(t, map[string]any{"tests": "passed"}, posted)
}

func TestFinalize_ServerError(t *testing.T) {
	srv := jsonServer(t, func(_ *http.Request, _ map[string]any) (int, any) {
		return http.StatusInternalServerError, map[string]any{"title": "fail"}
	})
	defer srv.Close()

	_, err := clientOf(t, srv).Finalize(context.Background(), "00000000-0000-0000-0000-000000000003", sendtoserver.Report{Tests: "passed"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "status 500")
}

func finalizedBody() map[string]any {
	return map[string]any{
		"case_file_id": "00000000-0000-0000-0000-000000000003",
		"verdict":      map[string]any{"outcome": "pass", "evaluated_at": "2026-01-01T00:00:00Z"},
		"counters":     map[string]any{},
	}
}

func quickFinalizeClient(t *testing.T, srv *httptest.Server) *gavelserver.Client {
	t.Helper()
	apiClient, err := gavelserver.New(srv.URL, "tok", gavelserver.WithFinalizePause(time.Millisecond))
	require.NoError(t, err)
	return apiClient
}

func TestFinalize_AFailureOfTheServerIsTriedAgain(t *testing.T) {
	var calls int
	srv := jsonServer(t, func(_ *http.Request, _ map[string]any) (int, any) {
		calls++
		if calls == 1 {
			return http.StatusInternalServerError, map[string]any{"title": "boom"}
		}
		return http.StatusOK, finalizedBody()
	})
	defer srv.Close()

	judgement, err := quickFinalizeClient(t, srv).Finalize(context.Background(), "00000000-0000-0000-0000-000000000003", sendtoserver.Report{Tests: "passed"})

	require.NoError(t, err)
	assert.Equal(t, "pass", judgement.Verdict.Outcome)
	assert.Equal(t, 2, calls)
}

func TestFinalize_GivesUpAfterTwoMoreTries(t *testing.T) {
	var calls int
	srv := jsonServer(t, func(_ *http.Request, _ map[string]any) (int, any) {
		calls++
		return http.StatusBadGateway, map[string]any{"title": "bad gateway"}
	})
	defer srv.Close()

	_, err := quickFinalizeClient(t, srv).Finalize(context.Background(), "00000000-0000-0000-0000-000000000003", sendtoserver.Report{Tests: "passed"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "status 502")
	assert.Equal(t, 3, calls)
}

func TestFinalize_ARefusalOfTheRequestIsNotTriedAgain(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusNotFound, http.StatusConflict} {
		var calls int
		srv := jsonServer(t, func(_ *http.Request, _ map[string]any) (int, any) {
			calls++
			return status, map[string]any{"title": "no"}
		})

		_, err := quickFinalizeClient(t, srv).Finalize(context.Background(), "00000000-0000-0000-0000-000000000003", sendtoserver.Report{Tests: "passed"})

		srv.Close()
		require.Error(t, err)
		assert.Equal(t, 1, calls, "status %d", status)
	}
}

func TestFinalize_ALostConnectionIsTriedAgain(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		calls++
		if calls == 1 {
			hijacked, _, err := writer.(http.Hijacker).Hijack()
			require.NoError(t, err)
			require.NoError(t, hijacked.Close())
			return
		}
		writer.Header().Set("Content-Type", "application/json")
		writeBody(t, writer, `{"case_file_id":"00000000-0000-0000-0000-000000000003","verdict":{"outcome":"pass","evaluated_at":"2026-01-01T00:00:00Z"},"counters":{}}`)
	}))
	defer srv.Close()

	judgement, err := quickFinalizeClient(t, srv).Finalize(context.Background(), "00000000-0000-0000-0000-000000000003", sendtoserver.Report{Tests: "passed"})

	require.NoError(t, err)
	assert.Equal(t, "pass", judgement.Verdict.Outcome)
	assert.Equal(t, 2, calls)
}

func TestFinalize_AConflictWithItsOwnLostRequestIsTriedAgain(t *testing.T) {
	answers := []int{http.StatusBadGateway, http.StatusConflict, http.StatusOK}
	var calls int
	srv := jsonServer(t, func(_ *http.Request, _ map[string]any) (int, any) {
		status := answers[calls]
		calls++
		if status != http.StatusOK {
			return status, map[string]any{"title": "not now", "status": status}
		}
		return status, finalizedBody()
	})
	defer srv.Close()

	judgement, err := quickFinalizeClient(t, srv).Finalize(context.Background(), "00000000-0000-0000-0000-000000000003", sendtoserver.Report{Tests: "passed"})

	require.NoError(t, err)
	assert.Equal(t, "pass", judgement.Verdict.Outcome)
	assert.Equal(t, 3, calls)
}

func TestFinalize_StopsWaitingWhenTheContextEnds(t *testing.T) {
	srv := jsonServer(t, func(_ *http.Request, _ map[string]any) (int, any) {
		return http.StatusInternalServerError, map[string]any{"title": "boom"}
	})
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	apiClient, err := gavelserver.New(srv.URL, "tok", gavelserver.WithFinalizePause(time.Hour))
	require.NoError(t, err)
	time.AfterFunc(50*time.Millisecond, cancel)

	_, err = apiClient.Finalize(ctx, "00000000-0000-0000-0000-000000000003", sendtoserver.Report{Tests: "passed"})

	require.ErrorIs(t, err, context.Canceled)
}

func TestFinalize_AnOutdatedServerSaysWhy(t *testing.T) {
	srv := jsonServer(t, func(_ *http.Request, _ map[string]any) (int, any) {
		return http.StatusBadRequest, map[string]any{"title": "this server judges the run itself: update the gavel CLI"}
	})
	defer srv.Close()

	_, err := clientOf(t, srv).Finalize(context.Background(), "00000000-0000-0000-0000-000000000003", sendtoserver.Report{Tests: "passed"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "status 400")
	assert.Contains(t, err.Error(), "judges the run itself")
}

func TestEvidenceToWire_ToolExecution(t *testing.T) {
	input := evidencedto.Evidence{
		Subtype:     "tool_execution",
		Source:      "bazel",
		CollectedAt: time.Now().UTC(),
		ToolExecution: &evidencedto.ToolExecution{Failures: []evidencedto.ToolFailure{
			{Tool: "bazel", Reason: "some targets failed to build", Degraded: false, Provenance: "catalog"},
			{Tool: "ruff", Reason: "timed out", Degraded: true, Provenance: "bridge"},
		}},
	}

	wire := gavelserver.EvidenceToWire(input)

	require.NotNil(t, wire.ToolExecution)
	require.Len(t, wire.ToolExecution.Failures, 2)
	assert.Equal(t, "bazel", wire.ToolExecution.Failures[0].Tool)
	assert.False(t, wire.ToolExecution.Failures[0].Degraded)
	assert.True(t, wire.ToolExecution.Failures[1].Degraded)
	require.NotNil(t, wire.ToolExecution.Failures[1].Provenance)
	assert.Equal(t, "bridge", string(*wire.ToolExecution.Failures[1].Provenance))
}

type pagedRuns struct {
	total    int
	requests []url.Values
}

func (p *pagedRuns) serve(t *testing.T) http.HandlerFunc {
	t.Helper()
	return func(writer http.ResponseWriter, req *http.Request) {
		query := req.URL.Query()
		p.requests = append(p.requests, query)
		limit := 50
		if raw := query.Get("limit"); raw != "" {
			_, err := fmt.Sscanf(raw, "%d", &limit)
			require.NoError(t, err)
		}
		require.LessOrEqual(t, limit, 200)
		offset := 0
		if cursor := query.Get("cursor"); cursor != "" {
			_, err := fmt.Sscanf(cursor, "after-%d", &offset)
			require.NoError(t, err)
		}
		end := min(offset+limit, p.total)
		items := make([]map[string]any, 0, end-offset)
		for i := offset; i < end; i++ {
			items = append(items, map[string]any{
				"id":                "00000000-0000-0000-0000-000000000001",
				"project_id":        "00000000-0000-0000-0000-000000000099",
				"commit_sha":        fmt.Sprintf("sha%04d", i),
				"branch":            "main",
				"total_findings":    1,
				"new_findings":      0,
				"existing_findings": 1,
				"resolved_findings": 0,
				"verdict_outcome":   "pass",
				"started_at":        "2026-06-14T10:00:00Z",
				"created_at":        "2026-06-14T10:01:00Z",
			})
		}
		var next any
		if end < p.total {
			next = fmt.Sprintf("after-%d", end)
		}
		writer.Header().Set("Content-Type", "application/json")
		require.NoError(t, json.NewEncoder(writer).Encode(map[string]any{"items": items, "next_cursor": next}))
	}
}

func TestListRuns_FollowsTheCursorUntilItHasAsManyRunsAsAsked(t *testing.T) {
	server := &pagedRuns{total: 1000}
	testSrv := httptest.NewServer(server.serve(t))
	defer testSrv.Close()
	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	runs, err := apiClient.ListRuns(context.Background(), "core", "", 450)

	require.NoError(t, err)
	require.Len(t, runs, 450)
	assert.Equal(t, "sha0000", runs[0].CommitSHA)
	assert.Equal(t, "sha0449", runs[449].CommitSHA)
	require.Len(t, server.requests, 3)
	assert.Equal(t, "200", server.requests[0].Get("limit"))
	assert.Empty(t, server.requests[0].Get("cursor"))
	assert.Equal(t, "200", server.requests[1].Get("limit"))
	assert.Equal(t, "after-200", server.requests[1].Get("cursor"))
	assert.Equal(t, "50", server.requests[2].Get("limit"))
	assert.Equal(t, "after-400", server.requests[2].Get("cursor"))
}

func TestListRuns_AskingForAFullPageIsOneRequest(t *testing.T) {
	server := &pagedRuns{total: 1000}
	testSrv := httptest.NewServer(server.serve(t))
	defer testSrv.Close()
	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	runs, err := apiClient.ListRuns(context.Background(), "core", "", 200)

	require.NoError(t, err)
	assert.Len(t, runs, 200)
	assert.Len(t, server.requests, 1)
}

func TestListRuns_StopsWhenTheServerHasNoMoreRuns(t *testing.T) {
	server := &pagedRuns{total: 230}
	testSrv := httptest.NewServer(server.serve(t))
	defer testSrv.Close()
	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	runs, err := apiClient.ListRuns(context.Background(), "core", "", 500)

	require.NoError(t, err)
	assert.Len(t, runs, 230)
	assert.Len(t, server.requests, 2)
}

func TestListRuns_StopsWhenTheServerRepeatsACursor(t *testing.T) {
	requests := 0
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		requests++
		writer.Header().Set("Content-Type", "application/json")
		require.NoError(t, json.NewEncoder(writer).Encode(map[string]any{
			"items": []map[string]any{{
				"id": "00000000-0000-0000-0000-000000000001", "project_id": "00000000-0000-0000-0000-000000000099",
				"commit_sha": "same", "branch": "main", "total_findings": 1, "new_findings": 0, "existing_findings": 1,
				"resolved_findings": 0, "verdict_outcome": "pass", "started_at": "2026-06-14T10:00:00Z", "created_at": "2026-06-14T10:01:00Z",
			}},
			"next_cursor": "stuck",
		}))
	}))
	defer testSrv.Close()
	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	runs, err := apiClient.ListRuns(context.Background(), "core", "", 1000)

	require.NoError(t, err)
	assert.Len(t, runs, 2)
	assert.Equal(t, 2, requests)
}

func TestListRuns_StopsWhenAnEmptyPageComesWithACursor(t *testing.T) {
	requests := 0
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		requests++
		writer.Header().Set("Content-Type", "application/json")
		require.NoError(t, json.NewEncoder(writer).Encode(map[string]any{"items": []any{}, "next_cursor": fmt.Sprintf("c%d", requests)}))
	}))
	defer testSrv.Close()
	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	runs, err := apiClient.ListRuns(context.Background(), "core", "", 1000)

	require.NoError(t, err)
	assert.Empty(t, runs)
	assert.Equal(t, 1, requests)
}

func TestListRuns_ReturnsNoMoreThanAskedWhenTheServerAnswersMore(t *testing.T) {
	server := &pagedRuns{total: 50}
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		q := req.URL.Query()
		q.Set("limit", "50")
		req.URL.RawQuery = q.Encode()
		server.serve(t)(writer, req)
	}))
	defer testSrv.Close()
	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	runs, err := apiClient.ListRuns(context.Background(), "core", "", 5)

	require.NoError(t, err)
	assert.Len(t, runs, 5)
}

func TestListRuns_AFailureOnALaterPageIsReported(t *testing.T) {
	requests := 0
	server := &pagedRuns{total: 1000}
	serve := server.serve(t)
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		requests++
		if requests == 2 {
			writer.WriteHeader(http.StatusInternalServerError)
			return
		}
		serve(writer, req)
	}))
	defer testSrv.Close()
	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	_, err = apiClient.ListRuns(context.Background(), "core", "", 450)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "status 500")
}

func TestEvidenceToWire_AnEmptyListOfFindingsIsSentAsAnEmptyList(t *testing.T) {
	wire := gavelserver.EvidenceToWire(evidencedto.Evidence{
		Subtype:     "code_quality",
		Source:      "golangci-lint",
		CollectedAt: time.Now().UTC(),
		Findings:    []evidencedto.Finding{},
	})

	encoded, err := json.Marshal(wire)

	require.NoError(t, err)
	assert.Contains(t, string(encoded), `"findings":[]`)
}

func TestEvidenceToWire_ArchitectureCarriesTheLayersWhenStated(t *testing.T) {
	input := evidencedto.Evidence{
		Subtype:     "architecture",
		Source:      "archtest",
		CollectedAt: time.Now().UTC(),
		Architecture: &evidencedto.Architecture{
			Violations: []evidencedto.Violation{
				{Rule: "layer-dep", SourcePkg: "domain/a", TargetPkg: "infra/b", SourceLayer: "domain", TargetLayer: "infra", Message: "bad import"},
				{Rule: "layer-dep", SourcePkg: "domain/c", TargetPkg: "infra/d", Message: "bad import"},
			},
		},
	}

	wire := gavelserver.EvidenceToWire(input)

	violations := wire.Architecture.Violations
	require.NotNil(t, violations[0].SourceLayer)
	require.NotNil(t, violations[0].TargetLayer)
	assert.Equal(t, "domain", *violations[0].SourceLayer)
	assert.Equal(t, "infra", *violations[0].TargetLayer)
	assert.Nil(t, violations[1].SourceLayer)
	assert.Nil(t, violations[1].TargetLayer)
}

func TestDeclareGavelspace_PostsTheKeysToTheEncodedName(t *testing.T) {
	var path, escaped string
	var body struct {
		ProjectKeys []string `json:"project_keys"`
	}
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		path, escaped = req.URL.Path, req.URL.EscapedPath()
		assert.NoError(t, json.NewDecoder(req.Body).Decode(&body))
		writer.Header().Set("Content-Type", "application/json")
		writeBody(t, writer, `{"created":true,"added":["core","cli"]}`)
	}))
	defer testSrv.Close()
	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	err = apiClient.DeclareGavelspace(context.Background(), "my space/x", []string{"core", "cli"})

	require.NoError(t, err)
	assert.Equal(t, "/api/v1/gavelspaces/my space/x/declaration", path)
	assert.Equal(t, "/api/v1/gavelspaces/my%20space%2Fx/declaration", escaped)
	assert.Equal(t, []string{"core", "cli"}, body.ProjectKeys)
}

func TestDeclareGavelspace_SendsNoMoreProjectsAtOnceThanTheServerAccepts(t *testing.T) {
	const accepted = 100
	keys := make([]string, 0, 2*accepted+1)
	for index := range 2*accepted + 1 {
		keys = append(keys, fmt.Sprintf("project-%d", index))
	}
	var sizes []int
	var received []string
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		var body struct {
			ProjectKeys []string `json:"project_keys"`
		}
		assert.NoError(t, json.NewDecoder(req.Body).Decode(&body))
		sizes = append(sizes, len(body.ProjectKeys))
		received = append(received, body.ProjectKeys...)
		writer.Header().Set("Content-Type", "application/json")
		writeBody(t, writer, `{"created":false,"added":[]}`)
	}))
	defer testSrv.Close()
	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	err = apiClient.DeclareGavelspace(context.Background(), "mono", keys)

	require.NoError(t, err)
	assert.Equal(t, []int{accepted, accepted, 1}, sizes)
	assert.Equal(t, keys, received)
}

func TestDeclareGavelspace_ATokenThatMayNotIsForbidden(t *testing.T) {
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/problem+json")
		writer.WriteHeader(http.StatusForbidden)
		writeBody(t, writer, `{"title":"forbidden","status":403}`)
	}))
	defer testSrv.Close()
	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	err = apiClient.DeclareGavelspace(context.Background(), "mono", []string{"core"})

	require.ErrorIs(t, err, sendtoserver.ErrForbidden)
}

func TestDeclareGavelspace_AnyOtherAnswerIsAnErrorWithItsStatus(t *testing.T) {
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/problem+json")
		writer.WriteHeader(http.StatusNotFound)
		writeBody(t, writer, `{"title":"these projects do not exist in this organization: core","status":404}`)
	}))
	defer testSrv.Close()
	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	err = apiClient.DeclareGavelspace(context.Background(), "mono", []string{"core"})

	require.Error(t, err)
	require.NotErrorIs(t, err, sendtoserver.ErrForbidden)
	assert.Contains(t, err.Error(), "status 404")
	assert.Contains(t, err.Error(), "these projects do not exist")
}

func TestOpenCaseFile_SaysTheGavelspaceOfGavelYamlWhenItHasOne(t *testing.T) {
	var sent map[string]any
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		require.NoError(t, json.NewDecoder(req.Body).Decode(&sent))
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusCreated)
		require.NoError(t, json.NewEncoder(writer).Encode(map[string]any{"case_file_id": "44444444-4444-4444-4444-444444444444"}))
	}))
	defer testSrv.Close()
	apiClient, err := gavelserver.New(testSrv.URL, "tok", gavelserver.WithGavelspace("shop"))
	require.NoError(t, err)

	_, err = apiClient.OpenCaseFile(context.Background(), "33333333-3333-3333-3333-333333333333", "abc", "main", time.Now(), false, nil)

	require.NoError(t, err)
	assert.Equal(t, "shop", sent["gavelspace"])
}

func TestOpenCaseFile_SaysNothingOfTheGavelspaceWhenNoneIsSet(t *testing.T) {
	var sent map[string]any
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		require.NoError(t, json.NewDecoder(req.Body).Decode(&sent))
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusCreated)
		require.NoError(t, json.NewEncoder(writer).Encode(map[string]any{"case_file_id": "44444444-4444-4444-4444-444444444444"}))
	}))
	defer testSrv.Close()
	apiClient, err := gavelserver.New(testSrv.URL, "tok")
	require.NoError(t, err)

	_, err = apiClient.OpenCaseFile(context.Background(), "33333333-3333-3333-3333-333333333333", "abc", "main", time.Now(), false, nil)

	require.NoError(t, err)
	assert.NotContains(t, sent, "gavelspace")
}

func TestOpenCaseFile_ShowsWhyTheServerRefusedTheGavelspace(t *testing.T) {
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/problem+json")
		writer.WriteHeader(http.StatusConflict)
		require.NoError(t, json.NewEncoder(writer).Encode(map[string]any{"type": "about:blank", "title": "the project backend of this organization belongs to the gavelspace shop", "status": 409}))
	}))
	defer testSrv.Close()
	apiClient, err := gavelserver.New(testSrv.URL, "tok", gavelserver.WithGavelspace("store"))
	require.NoError(t, err)

	_, err = apiClient.OpenCaseFile(context.Background(), "33333333-3333-3333-3333-333333333333", "abc", "main", time.Now(), false, nil)

	require.ErrorContains(t, err, "status 409")
	require.ErrorContains(t, err, "belongs to the gavelspace shop")
}

func TestFetchBaseline_AsksForTheGavelspaceOfGavelYamlAndShowsAnotherOwner(t *testing.T) {
	var asked string
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		asked = req.URL.Query().Get("gavelspace")
		writer.Header().Set("Content-Type", "application/problem+json")
		writer.WriteHeader(http.StatusConflict)
		require.NoError(t, json.NewEncoder(writer).Encode(map[string]any{"type": "about:blank", "title": "belongs to the gavelspace shop", "status": 409}))
	}))
	defer testSrv.Close()
	apiClient, err := gavelserver.New(testSrv.URL, "tok", gavelserver.WithGavelspace("store"))
	require.NoError(t, err)

	_, err = apiClient.FetchBaseline(context.Background(), "core")

	assert.Equal(t, "store", asked)
	require.ErrorContains(t, err, "status 409")
	require.ErrorContains(t, err, "belongs to the gavelspace shop")
}

func TestFinalize_ACounterWithNullCoverageIsNotMeasuredNotZero(t *testing.T) {
	srv := jsonServer(t, func(_ *http.Request, _ map[string]any) (int, any) {
		return http.StatusOK, map[string]any{
			"case_file_id": "00000000-0000-0000-0000-000000000003",
			"verdict":      map[string]any{"outcome": "pass", "evaluated_at": "2026-01-01T00:00:00Z"},
			"counters": map[string]any{
				"findings_count": 1, "coverage_percent": nil, "new_count": 0,
				"existing_count": 1, "resolved_count": 0, "has_tracking": true,
			},
		}
	})
	defer srv.Close()

	judgement, err := clientOf(t, srv).Finalize(context.Background(), "00000000-0000-0000-0000-000000000003", sendtoserver.Report{Tests: "not_run"})

	require.NoError(t, err)
	assert.Nil(t, judgement.Counters.CoveragePercent)
}

func TestEvidenceToWire_EmptyContentIsSentAsTheFieldsTheServerRequires(t *testing.T) {
	collected := time.Now().UTC()
	tests := []struct {
		name  string
		input evidencedto.Evidence
		sent  string
	}{
		{"no violations", evidencedto.Evidence{Subtype: "architecture", Source: "a", CollectedAt: collected, Architecture: &evidencedto.Architecture{}}, `"architecture":{"violations":[]}`},
		{"no dependencies", evidencedto.Evidence{Subtype: "license", Source: "a", CollectedAt: collected, License: &evidencedto.License{}}, `"license":{"dependencies":[]}`},
		{"no failures", evidencedto.Evidence{Subtype: "tool_execution", Source: "a", CollectedAt: collected, ToolExecution: &evidencedto.ToolExecution{}}, `"tool_execution":{"failures":[]}`},
		{"no lines", evidencedto.Evidence{Subtype: "coverage", Source: "a", CollectedAt: collected, Coverage: &evidencedto.Coverage{}}, `"total_lines":0`},
		{"no new lines", evidencedto.Evidence{Subtype: "new_code_coverage", Source: "a", CollectedAt: collected, NewCodeCoverage: &evidencedto.NewCodeCoverage{}}, `"coverable_lines":0`},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			encoded, err := json.Marshal(gavelserver.EvidenceToWire(testCase.input))

			require.NoError(t, err)
			assert.Contains(t, string(encoded), testCase.sent)
		})
	}
}

func TestFetchBaseline_ReadsWhetherTheCoverageHasItsFiles(t *testing.T) {
	baseline := fetchBaselineFrom(t, map[string]any{
		"fingerprints": []string{"fp-1"}, "architecture_ids": []string{}, "coverage_percent": 82.5, "has_previous": true,
		"coverage_has_files": true,
	})
	bare := fetchBaselineFrom(t, map[string]any{
		"fingerprints": []string{"fp-1"}, "architecture_ids": []string{}, "coverage_percent": 82.5, "has_previous": true,
	})

	assert.True(t, baseline.CoverageHasFiles)
	assert.False(t, bare.CoverageHasFiles)
}

func TestFinalizeSaysWhatTheRunDidNotLookAt(t *testing.T) {
	var posted map[string]any
	srv := jsonServer(t, func(req *http.Request, body map[string]any) (int, any) {
		posted = body
		return http.StatusOK, map[string]any{
			"case_file_id": "00000000-0000-0000-0000-000000000003",
			"verdict":      map[string]any{"outcome": "pass", "evaluated_at": time.Now().Format(time.RFC3339), "rulings": []any{}},
			"counters":     map[string]any{"findings_count": 0, "new_count": 0, "existing_count": 0, "resolved_count": 0, "has_tracking": true},
		}
	})
	defer srv.Close()

	_, err := clientOf(t, srv).Finalize(context.Background(), "00000000-0000-0000-0000-000000000003",
		sendtoserver.Report{Tests: "not_run", NotLookedAt: []finalize.NotLookedAt{{Source: "golangci-lint", Place: "pkg/skipped.go"}}})

	require.NoError(t, err)
	assert.Equal(t, []any{map[string]any{"source": "golangci-lint", "place": "pkg/skipped.go"}}, posted["not_looked_at"])
}

func TestFinalizeSaysNothingOfWhatItDidNotLookAtWhenItLookedAtEverything(t *testing.T) {
	var posted map[string]any
	srv := jsonServer(t, func(req *http.Request, body map[string]any) (int, any) {
		posted = body
		return http.StatusOK, map[string]any{
			"case_file_id": "00000000-0000-0000-0000-000000000003",
			"verdict":      map[string]any{"outcome": "pass", "evaluated_at": time.Now().Format(time.RFC3339), "rulings": []any{}},
			"counters":     map[string]any{"findings_count": 0, "new_count": 0, "existing_count": 0, "resolved_count": 0, "has_tracking": true},
		}
	})
	defer srv.Close()

	_, err := clientOf(t, srv).Finalize(context.Background(), "00000000-0000-0000-0000-000000000003", sendtoserver.Report{Tests: "not_run"})

	require.NoError(t, err)
	assert.NotContains(t, posted, "not_looked_at")
}

func TestFinalizeRefusesWithItsOwnErrorMoreThanTheServerAcceptsOfWhatItDidNotLookAt(t *testing.T) {
	requested := false
	srv := jsonServer(t, func(*http.Request, map[string]any) (int, any) {
		requested = true
		return http.StatusOK, map[string]any{}
	})
	defer srv.Close()
	many := make([]finalize.NotLookedAt, finalize.MaxNotLookedAt+1)
	for index := range many {
		many[index] = finalize.NotLookedAt{Source: "golangci-lint", Place: "a.go"}
	}

	_, err := clientOf(t, srv).Finalize(context.Background(), "00000000-0000-0000-0000-000000000003", sendtoserver.Report{Tests: "not_run", NotLookedAt: many})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "the server accepts at most 5000")
	assert.False(t, requested, "nothing was sent")
}
