package pipeline_test

import (
	"context"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/classify"
	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	ingestcov "github.com/usegavel/gavel/core/casefile/application/ingestcoverage"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	ingestfind "github.com/usegavel/gavel/core/casefile/application/ingestfindings"
	"github.com/usegavel/gavel/core/casefile/application/judge"
	"github.com/usegavel/gavel/core/casefile/application/submit"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/infrastructure/lcov"
	memcasefile "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectpolicy"
	"github.com/usegavel/gavel/core/casefile/infrastructure/sarif"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/judge/pipeline"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	"github.com/usegavel/gavel/core/project/domain/aggregates"
	projectrepo "github.com/usegavel/gavel/core/project/domain/repositories"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	memproject "github.com/usegavel/gavel/core/project/infrastructure/memory"
	"github.com/usegavel/gavel/core/project/projecttest"
)

const (
	testCommitSHA = "abc123def456"
	testBranch    = "main"
	testWorkspace = "/tmp/test-workspace"
)

type localFixture struct {
	deps      pipeline.Deps
	cfRepo    *memcasefile.CaseFileRepository
	projRepo  *memproject.ProjectRepository
	baselines *casefiletest.Baselines
}

func newLocalFixture(t *testing.T) localFixture {
	t.Helper()

	cfRepo := memcasefile.NewCaseFileRepository()
	projRepo := memproject.NewProjectRepository()
	baselines := casefiletest.NewBaselines()

	classifyH := classify.NewHandler(baselines)
	judgeH := judge.NewHandler(cfRepo, judgingPolicies(projRepo))
	createCF := createcasefile.NewHandler(cfRepo, judgingPolicies(projRepo))
	ingestEv := ingestevidence.NewHandler(cfRepo)
	finalizeH := finalize.NewHandler(cfRepo, judgingPolicies(projRepo), baselines, classifyH, judgeH, nil)
	submitH := submit.NewHandler(createCF, ingestEv, finalizeH)

	sarifParser := sarif.NewParser()
	lcovParser := lcov.NewParser()

	findingsH := ingestfind.NewHandler(map[string]ingestfind.Parser{
		"sarif": sarifParser,
	})
	coverageH := ingestcov.NewHandler(map[string]ingestcov.Parser{
		"lcov": lcovParser,
	})

	return localFixture{
		deps: pipeline.Deps{
			Log:          slog.Default(),
			Submit:       submitH,
			Findings:     findingsH,
			Coverage:     coverageH,
			ServerClient: nil,
		},
		cfRepo:    cfRepo,
		projRepo:  projRepo,
		baselines: baselines,
	}
}

func buildCollectedEvidence(t *testing.T, fingerprints []string, coveragePct float64) collectevidence.Result {
	t.Helper()

	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)

	findingDTOs := make([]evidencedto.Finding, 0, len(fingerprints))
	for idx, fingerprint := range fingerprints {
		findingDTOs = append(findingDTOs, evidencedto.Finding{
			Tool:          "test-linter",
			RuleID:        fmt.Sprintf("rule-%d", idx),
			Severity:      "error",
			FilePath:      fmt.Sprintf("file%d.go", idx),
			Line:          idx + 1,
			Message:       fmt.Sprintf("finding %d", idx),
			FingerprintID: fingerprint,
		})
	}

	var evidences []evidencedto.Evidence

	evidences = append(evidences, evidencedto.Evidence{
		Subtype:     evidence.SubtypeCodeQuality.String(),
		Source:      "test-linter",
		CollectedAt: now,
		Findings:    findingDTOs,
	})

	totalLines := 1000
	coveredLines := int(coveragePct * float64(totalLines) / 100)
	evidences = append(evidences, evidencedto.Evidence{
		Subtype:     evidence.SubtypeCoverage.String(),
		Source:      "test-coverage",
		CollectedAt: now,
		Coverage: &evidencedto.Coverage{
			TotalLines:   totalLines,
			CoveredLines: coveredLines,
		},
	})

	return collectevidence.Result{
		Evidences:     evidences,
		FindingsCount: len(fingerprints),
		CovPercent:    coveragePct,
		Fingerprints:  fingerprints,
		Findings:      findingDTOs,
	}
}

type projectOption func(t *testing.T, p *aggregates.Project)

func withGate(gate gatepolicy.Policy) projectOption {
	return func(_ *testing.T, p *aggregates.Project) {
		p.UpdateGatePolicy(gate, time.Now().UTC())
	}
}

func mustSeedProject(t *testing.T, repo *memproject.ProjectRepository, key string, opts ...projectOption) aggregates.Project {
	t.Helper()

	project, err := aggregates.NewProject(tenant.LocalTenantID, projecttest.Key(t, key), projecttest.Name(t, "Test "+key), projecttest.TargetPattern(t, "//..."))
	require.NoError(t, err)

	for _, opt := range opts {
		opt(t, &project)
	}

	project.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), project))
	return project
}

func mustBuildZeroToleranceGate(t *testing.T) gatepolicy.Policy {
	t.Helper()
	rule, err := gatepolicy.NewRule("code_quality", gatepolicy.StrategyZeroTolerance)
	require.NoError(t, err)
	gate, err := gatepolicy.NewPolicy([]gatepolicy.Rule{rule})
	require.NoError(t, err)
	return gate
}

func judgingPolicies(projects projectrepo.ProjectRepository) *projectpolicy.Translator {
	return projectpolicy.NewTranslator(getpolicy.NewHandler(projects))
}
