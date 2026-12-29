package api_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
)

func sentEvidence(subtype, content string) string {
	return fmt.Sprintf(`{"subtype":%q,"source":"tool","collected_at":"2026-01-01T00:00:00Z"%s}`, subtype, content)
}

func TestIngestCaseFileEvidenceRequiresWhatTheContractRequires(t *testing.T) {
	tests := []struct {
		name    string
		subtype string
		content string
		missing string
	}{
		{"findings absent", "code_quality", ``, "findings"},
		{"findings null", "code_quality", `,"findings":null`, "findings"},
		{"coverage absent", "coverage", ``, "coverage"},
		{"coverage without total lines", "coverage", `,"coverage":{"covered_lines":1}`, "total_lines"},
		{"coverage without covered lines", "coverage", `,"coverage":{"total_lines":1}`, "covered_lines"},
		{"coverage empty object", "coverage", `,"coverage":{}`, "total_lines"},
		{"coverage null total lines", "coverage", `,"coverage":{"total_lines":null,"covered_lines":1}`, "total_lines"},
		{"new code coverage empty object", "new_code_coverage", `,"new_code_coverage":{}`, "covered_lines"},
		{"new code coverage without coverable lines", "new_code_coverage", `,"new_code_coverage":{"covered_lines":1}`, "coverable_lines"},
		{"new code coverage null covered lines", "new_code_coverage", `,"new_code_coverage":{"covered_lines":null,"coverable_lines":1}`, "covered_lines"},
		{"license empty object", "license", `,"license":{}`, "dependencies"},
		{"license null dependencies", "license", `,"license":{"dependencies":null}`, "dependencies"},
		{"architecture empty object", "architecture", `,"architecture":{}`, "violations"},
		{"architecture misspelled violations", "architecture", `,"architecture":{"violation":[]}`, "violations"},
		{"architecture null violations", "architecture", `,"architecture":{"violations":null}`, "violations"},
		{"tool execution empty object", "tool_execution", `,"tool_execution":{}`, "failures"},
		{"tool execution null failures", "tool_execution", `,"tool_execution":{"failures":null}`, "failures"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			handler, _, projRepo := newMutationHandler(t)
			cfID := createCaseFileViaHandler(t, handler, seedProject(t, projRepo).ID().String())
			var body gen.IngestEvidenceRequest
			require.NoError(t, json.Unmarshal([]byte(sentEvidence(testCase.subtype, testCase.content)), &body))

			resp, err := handler.IngestCaseFileEvidence(authContext(), gen.IngestCaseFileEvidenceRequestObject{Id: httpx.ParseUUIDOrZero(cfID), Body: &body})

			require.NoError(t, err)
			refused, ok := resp.(gen.IngestCaseFileEvidence400JSONResponse)
			require.True(t, ok, "expected 400, got %T", resp)
			assert.Contains(t, refused.Title, testCase.missing)
		})
	}
}

func TestIngestCaseFileEvidenceAcceptsTheEmptyContentThatIsSent(t *testing.T) {
	tests := []struct {
		name    string
		subtype string
		content string
	}{
		{"no findings", "code_quality", `,"findings":[]`},
		{"coverage of nothing", "coverage", `,"coverage":{"total_lines":0,"covered_lines":0}`},
		{"new code of nothing", "new_code_coverage", `,"new_code_coverage":{"covered_lines":0,"coverable_lines":0}`},
		{"no dependencies", "license", `,"license":{"dependencies":[]}`},
		{"no violations", "architecture", `,"architecture":{"violations":[]}`},
		{"no failures", "tool_execution", `,"tool_execution":{"failures":[]}`},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			handler, _, projRepo := newMutationHandler(t)
			cfID := createCaseFileViaHandler(t, handler, seedProject(t, projRepo).ID().String())
			var body gen.IngestEvidenceRequest
			require.NoError(t, json.Unmarshal([]byte(sentEvidence(testCase.subtype, testCase.content)), &body))

			resp, err := handler.IngestCaseFileEvidence(authContext(), gen.IngestCaseFileEvidenceRequestObject{Id: httpx.ParseUUIDOrZero(cfID), Body: &body})

			require.NoError(t, err)
			assert.IsType(t, gen.IngestCaseFileEvidence201JSONResponse{}, resp)
		})
	}
}

func TestIngestCaseFileEvidenceRefusesMoreThanTheContentOfItsSubtype(t *testing.T) {
	tests := []struct {
		name    string
		subtype string
		content string
		want    string
	}{
		{"two contents", "coverage", `,"coverage":{"total_lines":1,"covered_lines":1},"findings":[]`, "exactly one"},
		{"the content of another subtype", "code_quality", `,"architecture":{"violations":[]}`, "requires findings"},
		{"empty list of another subtype beside its own", "architecture", `,"architecture":{"violations":[]},"license":{"dependencies":[]}`, "exactly one"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			handler, _, projRepo := newMutationHandler(t)
			cfID := createCaseFileViaHandler(t, handler, seedProject(t, projRepo).ID().String())
			var body gen.IngestEvidenceRequest
			require.NoError(t, json.Unmarshal([]byte(sentEvidence(testCase.subtype, testCase.content)), &body))

			resp, err := handler.IngestCaseFileEvidence(authContext(), gen.IngestCaseFileEvidenceRequestObject{Id: httpx.ParseUUIDOrZero(cfID), Body: &body})

			require.NoError(t, err)
			refused, ok := resp.(gen.IngestCaseFileEvidence400JSONResponse)
			require.True(t, ok, "expected 400, got %T", resp)
			assert.Contains(t, refused.Title, testCase.want)
		})
	}
}

func TestIngestCaseFileEvidenceAcceptsEverySubtypeThatReportsFindings(t *testing.T) {
	for _, subtype := range []string{"code_quality", "complexity", "sast", "secrets", "malware", "dast", "sca"} {
		t.Run(subtype, func(t *testing.T) {
			handler, _, projRepo := newMutationHandler(t)
			cfID := createCaseFileViaHandler(t, handler, seedProject(t, projRepo).ID().String())
			var body gen.IngestEvidenceRequest
			require.NoError(t, json.Unmarshal([]byte(sentEvidence(subtype, `,"findings":[]`)), &body))

			resp, err := handler.IngestCaseFileEvidence(authContext(), gen.IngestCaseFileEvidenceRequestObject{Id: httpx.ParseUUIDOrZero(cfID), Body: &body})

			require.NoError(t, err)
			assert.IsType(t, gen.IngestCaseFileEvidence201JSONResponse{}, resp)
		})
	}
}

func TestIngestCaseFileEvidenceRefusesASubtypeThatCarriesNoReport(t *testing.T) {
	handler, _, projRepo := newMutationHandler(t)
	cfID := createCaseFileViaHandler(t, handler, seedProject(t, projRepo).ID().String())
	var body gen.IngestEvidenceRequest
	require.NoError(t, json.Unmarshal([]byte(sentEvidence("tests", `,"findings":[]`)), &body))

	resp, err := handler.IngestCaseFileEvidence(authContext(), gen.IngestCaseFileEvidenceRequestObject{Id: httpx.ParseUUIDOrZero(cfID), Body: &body})

	require.NoError(t, err)
	assert.IsType(t, gen.IngestCaseFileEvidence400JSONResponse{}, resp)
}
