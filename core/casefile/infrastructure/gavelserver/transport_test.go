package gavelserver_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	"github.com/usegavel/gavel/core/casefile/infrastructure/gavelserver"
)

const (
	transportCaseFile = "660e8400-e29b-41d4-a716-446655440000"
	firstPartID       = "00000000-0000-4000-8000-000000000001"
)

var collectedAt = time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)

func reported(fingerprint string) evidencedto.Finding {
	return evidencedto.Finding{
		Tool: "revive", RuleID: "rule", Severity: "warning", FilePath: fingerprint + ".go", Line: 3,
		Message: "message " + fingerprint, FingerprintID: fingerprint, Provenance: "catalog",
	}
}

func evidenceOf(findings ...evidencedto.Finding) evidencedto.Evidence {
	return evidencedto.Evidence{ID: firstPartID, Subtype: "code_quality", Source: "revive", CollectedAt: collectedAt, Findings: findings}
}

type posted struct {
	mu     sync.Mutex
	bodies []map[string]any
}

func (p *posted) all() []map[string]any {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]map[string]any(nil), p.bodies...)
}

func (p *posted) fingerprints(index int) []string {
	found := p.all()[index]["findings"].([]any)
	out := make([]string, 0, len(found))
	for _, each := range found {
		out = append(out, each.(map[string]any)["fingerprint"].(string))
	}
	return out
}

func recordingServer(t *testing.T, status int, failOn map[int]int) (*httptest.Server, *posted) {
	t.Helper()
	held := &posted{}
	srv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		var body map[string]any
		assert.NoError(t, json.NewDecoder(req.Body).Decode(&body))
		held.mu.Lock()
		held.bodies = append(held.bodies, body)
		position := len(held.bodies) - 1
		held.mu.Unlock()
		code := status
		if failing, fails := failOn[position]; fails {
			code = failing
		}
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(code)
		_, err := writer.Write([]byte(`{"evidence_id":"00000000-0000-0000-0000-000000000004","title":"refused"}`))
		assert.NoError(t, err)
	}))
	t.Cleanup(srv.Close)
	return srv, held
}

func limitedClient(t *testing.T, srv *httptest.Server, limit int) *gavelserver.Client {
	t.Helper()
	apiClient, err := gavelserver.New(srv.URL, "tok", gavelserver.WithEvidenceLimit(limit))
	require.NoError(t, err)
	return apiClient
}

func sixFindings() []evidencedto.Finding {
	findings := make([]evidencedto.Finding, 0, 6)
	for index := range 6 {
		findings = append(findings, reported(fmt.Sprintf("f%d", index)))
	}
	return findings
}

func TestIngestEvidence_SplitsWhatDoesNotFitInOneRequest(t *testing.T) {
	srv, held := recordingServer(t, http.StatusCreated, nil)
	findings := sixFindings()
	limit := gavelserver.EstimatedBytes(evidenceOf(findings[0], findings[1])) + 1

	err := limitedClient(t, srv, limit).IngestEvidence(context.Background(), transportCaseFile, evidenceOf(findings...))

	require.NoError(t, err)
	require.Len(t, held.all(), 3)
	assert.Equal(t, []string{"f0", "f1"}, held.fingerprints(0))
	assert.Equal(t, []string{"f2", "f3"}, held.fingerprints(1))
	assert.Equal(t, []string{"f4", "f5"}, held.fingerprints(2))
}

func TestIngestEvidence_KeepsTheIdOnTheFirstPartOnly(t *testing.T) {
	srv, held := recordingServer(t, http.StatusCreated, nil)
	findings := sixFindings()
	limit := gavelserver.EstimatedBytes(evidenceOf(findings[0], findings[1])) + 1

	require.NoError(t, limitedClient(t, srv, limit).IngestEvidence(context.Background(), transportCaseFile, evidenceOf(findings...)))

	bodies := held.all()
	assert.Equal(t, firstPartID, bodies[0]["id"])
	assert.NotContains(t, bodies[1], "id")
	assert.NotContains(t, bodies[2], "id")
	for _, body := range bodies {
		assert.Equal(t, "revive", body["source"])
		assert.Equal(t, "code_quality", body["subtype"])
	}
}

func TestIngestEvidence_SplitsOneFindingPerPartWhenEachIsBiggerThanTheLimit(t *testing.T) {
	srv, held := recordingServer(t, http.StatusCreated, nil)
	single := gavelserver.EstimatedBytes(evidenceOf(reported("a")))

	err := limitedClient(t, srv, single+single/2).IngestEvidence(context.Background(), transportCaseFile, evidenceOf(reported("a"), reported("b"), reported("c")))

	require.NoError(t, err)
	assert.Len(t, held.all(), 3)
}

func TestIngestEvidence_SendsInOneRequestWhatFits(t *testing.T) {
	srv, held := recordingServer(t, http.StatusCreated, nil)

	err := clientOf(t, srv).IngestEvidence(context.Background(), transportCaseFile, evidenceOf(sixFindings()...))

	require.NoError(t, err)
	require.Len(t, held.all(), 1)
	assert.Equal(t, []string{"f0", "f1", "f2", "f3", "f4", "f5"}, held.fingerprints(0))
}

func TestIngestEvidence_NeverSplitsEvidenceThatHasNoFindings(t *testing.T) {
	srv, held := recordingServer(t, http.StatusCreated, nil)
	coverage := evidencedto.Evidence{Subtype: "coverage", Source: "bazel", CollectedAt: collectedAt, Coverage: &evidencedto.Coverage{TotalLines: 10, CoveredLines: 5}}

	require.NoError(t, limitedClient(t, srv, 1).IngestEvidence(context.Background(), transportCaseFile, coverage))

	assert.Len(t, held.all(), 1)
}

func TestIngestEvidence_SplitsAtTheLimitOfThreeMegabytesByDefault(t *testing.T) {
	srv, held := recordingServer(t, http.StatusCreated, nil)
	findings := make([]evidencedto.Finding, 0, 3000)
	for index := range 3000 {
		each := reported(fmt.Sprintf("f%d", index))
		each.Message = strings.Repeat("m", 1000)
		findings = append(findings, each)
	}

	require.NoError(t, clientOf(t, srv).IngestEvidence(context.Background(), transportCaseFile, evidenceOf(findings...)))

	bodies := held.all()
	require.Greater(t, len(bodies), 1)
	total := 0
	for index := range bodies {
		total += len(held.fingerprints(index))
		part := evidenceOf(findings[total-len(held.fingerprints(index)) : total]...)
		assert.LessOrEqual(t, gavelserver.EstimatedBytes(part), gavelserver.MaxEvidenceBytes)
	}
	assert.Equal(t, 3000, total)
}

func TestIngestEvidence_StopsAtThePartTheServerRefuses(t *testing.T) {
	srv, held := recordingServer(t, http.StatusCreated, map[int]int{1: http.StatusBadRequest})
	findings := sixFindings()
	limit := gavelserver.EstimatedBytes(evidenceOf(findings[0], findings[1])) + 1

	err := limitedClient(t, srv, limit).IngestEvidence(context.Background(), transportCaseFile, evidenceOf(findings...))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "status 400")
	assert.Len(t, held.all(), 2)
}

func filesNamed(count int, content string) []sendtoserver.SourceFile {
	files := make([]sendtoserver.SourceFile, 0, count)
	for index := range count {
		files = append(files, sendtoserver.SourceFile{Path: fmt.Sprintf("f%04d.go", index), Content: content})
	}
	return files
}

func sourceServer(t *testing.T, failOn map[int]int) (*httptest.Server, *posted) {
	t.Helper()
	held := &posted{}
	srv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		var body map[string]any
		assert.NoError(t, json.NewDecoder(req.Body).Decode(&body))
		held.mu.Lock()
		held.bodies = append(held.bodies, body)
		position := len(held.bodies) - 1
		held.mu.Unlock()
		if failing, fails := failOn[position]; fails {
			writer.Header().Set("Content-Type", "application/problem+json")
			writer.WriteHeader(failing)
			_, err := writer.Write([]byte(`{"type":"about:blank","title":"request body too large","status":413}`))
			assert.NoError(t, err)
			return
		}
		writer.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)
	return srv, held
}

func sizes(held *posted) []int {
	bodies := held.all()
	out := make([]int, 0, len(bodies))
	for _, body := range bodies {
		out = append(out, len(body["files"].([]any)))
	}
	return out
}

func TestUploadSource_SendsAtMostFiveHundredFilesInARequest(t *testing.T) {
	srv, held := sourceServer(t, nil)

	upload, err := clientOf(t, srv).UploadSource(context.Background(), transportCaseFile, filesNamed(1200, "x"))

	require.NoError(t, err)
	assert.Equal(t, []int{500, 500, 200}, sizes(held))
	assert.Empty(t, upload.LeftOut)
	assert.Empty(t, upload.Failed)
}

func TestUploadSource_KeepsEachRequestWellUnderTheLimitOfTheServerOnceEncoded(t *testing.T) {
	srv, held := sourceServer(t, nil)
	megabyte := 1 << 20
	files := []sendtoserver.SourceFile{
		{Path: "a.go", Content: strings.Repeat("a", megabyte+megabyte/2)},
		{Path: "b.go", Content: strings.Repeat("b", megabyte+megabyte/2)},
		{Path: "c.go", Content: strings.Repeat("c", megabyte+megabyte/2)},
	}

	_, err := clientOf(t, srv).UploadSource(context.Background(), transportCaseFile, files)

	require.NoError(t, err)
	assert.Equal(t, []int{2, 1}, sizes(held))
	for _, body := range held.all() {
		encoded, marshalErr := json.Marshal(body)
		require.NoError(t, marshalErr)
		assert.Less(t, len(encoded), 5<<20)
	}
}

func TestUploadSource_CountsWhatTheEscapesAddWhenItMeasuresAFile(t *testing.T) {
	srv, held := sourceServer(t, nil)
	files := []sendtoserver.SourceFile{
		{Path: "quotes.txt", Content: strings.Repeat(`"`, 3<<20)},
		{Path: "small.go", Content: "package small"},
	}

	upload, err := clientOf(t, srv).UploadSource(context.Background(), transportCaseFile, files)

	require.NoError(t, err)
	assert.Equal(t, []int{1}, sizes(held))
	assert.Equal(t, []string{"quotes.txt"}, upload.LeftOut)
}

func TestUploadSource_LeavesOutTheFileThatDoesNotFitInARequestByItself(t *testing.T) {
	srv, held := sourceServer(t, nil)
	files := []sendtoserver.SourceFile{
		{Path: "huge.txt", Content: strings.Repeat("h", 6<<20)},
		{Path: "small.go", Content: "package small"},
	}

	upload, err := clientOf(t, srv).UploadSource(context.Background(), transportCaseFile, files)

	require.NoError(t, err)
	assert.Equal(t, []int{1}, sizes(held))
	assert.Equal(t, []string{"huge.txt"}, upload.LeftOut)
}

func TestUploadSource_KeepsSendingTheNextBatchWhenOneFails(t *testing.T) {
	srv, held := sourceServer(t, map[int]int{0: http.StatusRequestEntityTooLarge})

	upload, err := clientOf(t, srv).UploadSource(context.Background(), transportCaseFile, filesNamed(600, "x"))

	require.NoError(t, err)
	assert.Equal(t, []int{500, 100}, sizes(held))
	require.Len(t, upload.Failed, 1)
	assert.Equal(t, 500, upload.Failed[0].Files)
	assert.Contains(t, upload.Failed[0].Err.Error(), "request body too large")
}
