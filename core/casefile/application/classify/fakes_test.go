package classify_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var testTenant = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

func seedBaseline(t *testing.T, repo *casefiletest.Baselines, projectID projectvo.ProjectID, branch string, fingerprints ...string) {
	t.Helper()
	casefiletest.SeedBaseline(t, repo, testTenant, projectID, branch, standing.New(fingerprints, standing.UnknownViolations(), standing.Unmeasured()))
}
