package api_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/getbaseline"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	"github.com/usegavel/gavel/core/casefile/application/preparebaseline"
	"github.com/usegavel/gavel/core/casefile/application/recordbaseline"
	"github.com/usegavel/gavel/core/casefile/application/submit"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/infrastructure/baselinefinder"
	"github.com/usegavel/gavel/core/casefile/infrastructure/gavelserver"
	memcf "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	casefilev1 "github.com/usegavel/gavel/core/casefile/userinterface/api"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
	memproject "github.com/usegavel/gavel/core/project/infrastructure/memory"
)

func foundBy(tool, file, fingerprint string) evidencedto.Evidence {
	return evidencedto.Evidence{
		Subtype:     "code_quality",
		Source:      tool,
		CollectedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		Findings:    []evidencedto.Finding{{Tool: tool, RuleID: "rule", Severity: "warning", FilePath: file, Line: 1, Message: "found", FingerprintID: fingerprint}},
	}
}

func cleanBy(tool string) evidencedto.Evidence {
	return evidencedto.Evidence{Subtype: "code_quality", Source: tool, CollectedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Findings: []evidencedto.Finding{}}
}

type countersOf struct {
	New, Existing, Resolved int
}

func finalizeLookingAt(t *testing.T, handler *casefilev1.Handler, projectID, commit, pattern string, evidences ...evidencedto.Evidence) countersOf {
	t.Helper()
	body := &gen.CreateCaseFileRequest{ProjectId: httpx.ParseUUIDOrZero(projectID), CommitSha: commit, Branch: "main"}
	if pattern != "" {
		body.Scope = &gen.RunScope{Pattern: pattern}
	}
	created, err := handler.CreateCaseFile(authContext(), gen.CreateCaseFileRequestObject{Body: body})
	require.NoError(t, err)
	opened, ok := created.(gen.CreateCaseFile201JSONResponse)
	require.True(t, ok, "expected 201, got %T", created)
	for _, collected := range evidences {
		resp, err := handler.IngestCaseFileEvidence(authContext(), gen.IngestCaseFileEvidenceRequestObject{Id: opened.CaseFileId, Body: wireOf(t, collected)})
		require.NoError(t, err)
		require.IsType(t, gen.IngestCaseFileEvidence201JSONResponse{}, resp)
	}
	resp, err := handler.FinalizeCaseFile(authContext(), gen.FinalizeCaseFileRequestObject{Id: opened.CaseFileId, Body: &gen.FinalizeCaseFileRequest{Tests: gen.Passed}})
	require.NoError(t, err)
	finalized, ok := resp.(gen.FinalizeCaseFile200JSONResponse)
	require.True(t, ok, "expected 200, got %T", resp)
	return countersOf{New: int(finalized.Counters.NewCount), Existing: int(finalized.Counters.ExistingCount), Resolved: int(finalized.Counters.ResolvedCount)}
}

func wireOf(t *testing.T, collected evidencedto.Evidence) *gen.IngestEvidenceRequest {
	t.Helper()
	encoded, err := json.Marshal(gavelserver.EvidenceToWire(collected))
	require.NoError(t, err)
	var body gen.IngestEvidenceRequest
	require.NoError(t, json.Unmarshal(encoded, &body))
	return &body
}

type twoPlaces struct {
	server  *casefilev1.Handler
	local   *casefiletest.Baselines
	submit  *submit.Handler
	project string
	prepare func(t *testing.T)
}

func serverAndLocalWith(t *testing.T) twoPlaces {
	t.Helper()
	projects := memproject.NewProjectRepository()
	project := saveProjectWithGate(t, projects, gateOf(t))
	cfRepo := memcf.NewCaseFileRepository()
	serverBaselines := memcf.NewBaselineRepository()
	policies := judgingPolicies(projects)
	server := casefilev1.New(casefilev1.Deps{
		CreateCaseFile:   createcasefile.NewHandler(cfRepo, policies, memcf.LocalRegistry{}),
		IngestEvidence:   ingestevidence.NewHandler(cfRepo, ingestevidence.DiscardedFileCoverage{}),
		FinalizeCaseFile: finalize.NewHandler(cfRepo, policies, serverBaselines, recordbaseline.NewHandler(cfRepo, policies, serverBaselines)),
		GetBaseline:      getbaseline.NewHandler(policies, baselinefinder.New(serverBaselines), &fakeProjectIDs{id: project.ID().String()}, memcf.LocalRegistry{}),
		Now:              func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) },
	})
	localBaselines := casefiletest.NewBaselines()
	localCaseFiles := memcf.NewCaseFileRepository()
	return twoPlaces{
		server:  server,
		local:   localBaselines,
		project: project.ID().String(),
		submit: submit.NewHandler(
			createcasefile.NewHandler(localCaseFiles, policies, memcf.LocalRegistry{}),
			ingestevidence.NewHandler(localCaseFiles, ingestevidence.DiscardedFileCoverage{}),
			finalize.NewHandler(localCaseFiles, policies, localBaselines, recordbaseline.NewHandler(localCaseFiles, policies, localBaselines)),
		),
		prepare: func(t *testing.T) {
			t.Helper()
			command, err := preparebaseline.NewCommand(testTenant, []preparebaseline.ProjectInput{{ID: project.ID().String(), Key: "core", Name: "core", DefaultBranch: "main"}})
			require.NoError(t, err)
			_, err = preparebaseline.NewHandler(localBaselines, preparebaseline.WithFetcher(baselineOfTheHandler{handler: server, projects: projects, project: project})).Execute(context.Background(), command)
			require.NoError(t, err)
		},
	}
}

func (places twoPlaces) runLocally(t *testing.T, commit, pattern string, evidences ...evidencedto.Evidence) countersOf {
	t.Helper()
	command, err := submit.NewCommand(testTenant, places.project, commit, "main", evidences, finalize.Reported{Tests: "passed"}, nil, false, false, time.Now().UTC())
	require.NoError(t, err)
	if pattern != "" {
		command = command.LookingAt(pattern, nil)
	}
	result, err := places.submit.Execute(context.Background(), command.WithoutBaselineUpdate(true))
	require.NoError(t, err)
	return countersOf{New: result.Counters.NewCount, Existing: result.Counters.ExistingCount, Resolved: result.Counters.ResolvedCount}
}

func TestATakenOutToolResolvesNothingTheSameLocallyAndOnTheServer(t *testing.T) {
	places := serverAndLocalWith(t)
	finalizeLookingAt(t, places.server, places.project, "c1", "//...", foundBy("eslint", "frontend/app.ts", "fp-web"), foundBy("clippy", "backend/lib.rs", "fp-rust"))
	places.prepare(t)
	remaining := []evidencedto.Evidence{foundBy("clippy", "backend/lib.rs", "fp-rust")}

	onTheServer := finalizeLookingAt(t, places.server, places.project, "c2", "//...", remaining...)
	local := places.runLocally(t, "c2", "//...", remaining...)

	assert.Zero(t, onTheServer.Resolved)
	assert.Equal(t, onTheServer, local)
}

func TestANarrowerPatternResolvesNothingOutsideItTheSameLocallyAndOnTheServer(t *testing.T) {
	places := serverAndLocalWith(t)
	finalizeLookingAt(t, places.server, places.project, "c1", "//...", foundBy("eslint", "frontend/app.ts", "fp-web"), foundBy("clippy", "backend/lib.rs", "fp-rust"))
	places.prepare(t)
	narrower := []evidencedto.Evidence{cleanBy("eslint"), foundBy("clippy", "backend/lib.rs", "fp-rust")}

	onTheServer := finalizeLookingAt(t, places.server, places.project, "c2", "//backend/...", narrower...)
	local := places.runLocally(t, "c2", "//backend/...", narrower...)

	assert.Zero(t, onTheServer.Resolved)
	assert.Equal(t, onTheServer, local)
}

func TestAFixInsideWhatTheRunLookedAtResolvesTheSameLocallyAndOnTheServer(t *testing.T) {
	places := serverAndLocalWith(t)
	finalizeLookingAt(t, places.server, places.project, "c1", "//...", foundBy("eslint", "frontend/app.ts", "fp-web"), foundBy("clippy", "backend/lib.rs", "fp-rust"))
	places.prepare(t)
	fixed := []evidencedto.Evidence{cleanBy("eslint"), foundBy("clippy", "backend/lib.rs", "fp-rust")}

	onTheServer := finalizeLookingAt(t, places.server, places.project, "c2", "//...", fixed...)
	local := places.runLocally(t, "c2", "//...", fixed...)

	assert.Equal(t, 1, onTheServer.Resolved)
	assert.Equal(t, onTheServer, local)
}
