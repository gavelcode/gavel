package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	"github.com/usegavel/gavel/core/casefile/application/recordbaseline"
	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	"github.com/usegavel/gavel/core/casefile/infrastructure/gavelserver"
	memcf "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	casefilev1 "github.com/usegavel/gavel/core/casefile/userinterface/api"
	"github.com/usegavel/gavel/core/platform/application/apperr"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	memproject "github.com/usegavel/gavel/core/project/infrastructure/memory"
)

type racingBaselines struct {
	*memcf.BaselineRepository
}

func (racingBaselines) Save(context.Context, baseline.Baseline) error {
	return fmt.Errorf("lost the race: %w", failure.New("concurrent update", failure.Conflict))
}

func TestABaselineThatCouldNotBeRecordedAnswers500EvenWhenItsCauseIsAConflict(t *testing.T) {
	projects := memproject.NewProjectRepository()
	project := saveProjectWithGate(t, projects, gateOf(t, ruleOf(t, "code_quality", gatepolicy.StrategyZeroTolerance)))
	cfRepo := memcf.NewCaseFileRepository()
	baselines := racingBaselines{memcf.NewBaselineRepository()}
	policies := judgingPolicies(projects)
	server := casefilev1.New(casefilev1.Deps{
		CreateCaseFile:   createcasefile.NewHandler(cfRepo, policies, memcf.LocalRegistry{}),
		IngestEvidence:   ingestevidence.NewHandler(cfRepo, ingestevidence.DiscardedFileCoverage{}),
		FinalizeCaseFile: finalize.NewHandler(cfRepo, policies, baselines, recordbaseline.NewHandler(cfRepo, policies, baselines)),
		Now:              func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) },
	})
	created, err := server.CreateCaseFile(authContext(), gen.CreateCaseFileRequestObject{
		Body: &gen.CreateCaseFileRequest{ProjectId: httpx.ParseUUIDOrZero(project.ID().String()), CommitSha: "c1", Branch: "main"},
	})
	require.NoError(t, err)
	opened := created.(gen.CreateCaseFile201JSONResponse)
	encoded, err := json.Marshal(gavelserver.EvidenceToWire(findingsOn("a")))
	require.NoError(t, err)
	var body gen.IngestEvidenceRequest
	require.NoError(t, json.Unmarshal(encoded, &body))
	ingested, err := server.IngestCaseFileEvidence(authContext(), gen.IngestCaseFileEvidenceRequestObject{Id: opened.CaseFileId, Body: &body})
	require.NoError(t, err)
	require.IsType(t, gen.IngestCaseFileEvidence201JSONResponse{}, ingested)

	_, err = server.FinalizeCaseFile(authContext(), gen.FinalizeCaseFileRequestObject{Id: opened.CaseFileId, Body: &gen.FinalizeCaseFileRequest{Tests: gen.Passed}})

	require.Error(t, err)
	assert.Equal(t, apperr.Internal, apperr.Of(err))
}
