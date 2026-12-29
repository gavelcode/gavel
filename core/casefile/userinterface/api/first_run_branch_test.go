package api_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/infrastructure/gavelserver"
	casefilev1 "github.com/usegavel/gavel/core/casefile/userinterface/api"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	memproject "github.com/usegavel/gavel/core/project/infrastructure/memory"
)

func findingsOn(fingerprints ...string) evidencedto.Evidence {
	found := make([]evidencedto.Finding, 0, len(fingerprints))
	for _, fingerprint := range fingerprints {
		found = append(found, evidencedto.Finding{Tool: "golangci-lint", RuleID: "errcheck", Severity: "error", FilePath: "a.go", Line: 3, Message: "unchecked", FingerprintID: fingerprint})
	}
	return evidencedto.Evidence{Subtype: "code_quality", Source: "golangci-lint", CollectedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Findings: found}
}

func finalizeOnBranch(t *testing.T, handler *casefilev1.Handler, projectID, branch, commit string, evidences ...evidencedto.Evidence) gen.FinalizedCaseFile {
	t.Helper()
	created, err := handler.CreateCaseFile(authContext(), gen.CreateCaseFileRequestObject{
		Body: &gen.CreateCaseFileRequest{ProjectId: httpx.ParseUUIDOrZero(projectID), CommitSha: commit, Branch: branch},
	})
	require.NoError(t, err)
	opened, ok := created.(gen.CreateCaseFile201JSONResponse)
	require.True(t, ok, "expected 201, got %T", created)
	for _, collected := range evidences {
		encoded, err := json.Marshal(gavelserver.EvidenceToWire(collected))
		require.NoError(t, err)
		var body gen.IngestEvidenceRequest
		require.NoError(t, json.Unmarshal(encoded, &body))
		resp, err := handler.IngestCaseFileEvidence(authContext(), gen.IngestCaseFileEvidenceRequestObject{Id: opened.CaseFileId, Body: &body})
		require.NoError(t, err)
		require.IsType(t, gen.IngestCaseFileEvidence201JSONResponse{}, resp)
	}
	resp, err := handler.FinalizeCaseFile(authContext(), gen.FinalizeCaseFileRequestObject{
		Id:   opened.CaseFileId,
		Body: &gen.FinalizeCaseFileRequest{Tests: gen.Passed},
	})
	require.NoError(t, err)
	finalized, ok := resp.(gen.FinalizeCaseFile200JSONResponse)
	require.True(t, ok, "expected 200, got %T", resp)
	return gen.FinalizedCaseFile(finalized)
}

func followBranch(t *testing.T, projects *memproject.ProjectRepository, project projectagg.Project, name string) {
	t.Helper()
	branch, err := valueobjects.NewBranch(name)
	require.NoError(t, err)
	stored, err := projects.FindByID(context.Background(), project.TenantID(), project.ID())
	require.NoError(t, err)
	_, err = stored.FollowDefaultBranch(branch, time.Now().UTC())
	require.NoError(t, err)
	require.NoError(t, projects.Save(context.Background(), stored))
}

func TestAFindingTheFirstRunOfABranchRefusedIsStillNewWhenThatBranchBecomesTheDefault(t *testing.T) {
	handler, _, projects := newMutationHandler(t)
	project := saveProjectWithGate(t, projects, gateOf(t, ruleOf(t, "code_quality", gatepolicy.StrategyZeroTolerance)))
	projectID := project.ID().String()
	clean := finalizeOnBranch(t, handler, projectID, "main", "c1", findingsOn())
	require.Equal(t, gen.Pass, clean.Verdict.Outcome)

	refused := finalizeOnBranch(t, handler, projectID, "release", "c2", findingsOn("fp-refused"))
	require.Equal(t, gen.Fail, refused.Verdict.Outcome)
	followBranch(t, projects, project, "release")
	again := finalizeOnBranch(t, handler, projectID, "release", "c3", findingsOn("fp-refused"))

	assert.Equal(t, gen.Fail, again.Verdict.Outcome)
	assert.EqualValues(t, 1, again.Counters.NewCount, "the finding was refused, so it is new against the baseline of the new default branch")
	assert.EqualValues(t, 0, again.Counters.ExistingCount)
}
