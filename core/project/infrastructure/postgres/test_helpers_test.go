package postgres_test

import (
	"context"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
)

var testTenantID = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

func setupDB(t *testing.T) *database.DB {
	testDB := testkit.TestDB(t)
	seedTenant(t, testDB)
	return testDB
}

func seedTenant(t *testing.T, testDB *database.DB) {
	t.Helper()
	_, err := testDB.ExecContext(context.Background(),
		`INSERT INTO iam_tenants (id, slug, display_name, status, created_at) VALUES (?, ?, ?, ?, ?)`,
		testTenantID.UUID(), "test-tenant", "Test Tenant", "active", database.Now())
	require.NoError(t, err)
}

func mustGenerateProjectID(t *testing.T) projectvo.ProjectID {
	t.Helper()
	id, err := projectvo.ParseProjectID(uuid.NewString())
	require.NoError(t, err)
	return id
}

func newTestCaseFile(t *testing.T, projectID projectvo.ProjectID, commitSHA, branch string) casefileagg.CaseFile {
	t.Helper()
	startedAt := time.Now().UTC()
	commitSHA1, err := casefilevo.NewCommitSHA(commitSHA)
	require.NoError(t, err)
	branch1, err := casefilevo.NewBranch(branch)
	require.NoError(t, err)
	cf, err := casefileagg.NewCaseFile(testTenantID, projectID, commitSHA1, branch1, startedAt, startedAt)
	require.NoError(t, err)
	return cf
}

func newFindingsEvidence(t *testing.T) evidence.Evidence {
	t.Helper()
	fp1, err := finding.NewFingerprintID("fp-aaa")
	require.NoError(t, err)
	fp2, err := finding.NewFingerprintID("fp-bbb")
	require.NoError(t, err)

	f1, err := finding.NewFinding("pmd", "UnusedVariable", finding.SeverityWarning, "src/Foo.java", 10, "unused var x", fp1)
	require.NoError(t, err)
	f2, err := finding.NewFinding("spotbugs", "NP_NULL_DEREF", finding.SeverityError, "src/Bar.java", 25, "null deref", fp2)
	require.NoError(t, err)

	fc, err := finding.NewContent(evidence.SubtypeCodeQuality, []finding.Finding{f1, f2})
	require.NoError(t, err)
	ev, err := evidence.NewEvidence(evidence.SubtypeCodeQuality, "pmd", fc, time.Now().UTC())
	require.NoError(t, err)
	return ev
}

func newMultiSeverityEvidence(t *testing.T) evidence.Evidence {
	t.Helper()
	fp1, err := finding.NewFingerprintID("fp-err-1")
	require.NoError(t, err)
	fp2, err := finding.NewFingerprintID("fp-warn-1")
	require.NoError(t, err)
	fp3, err := finding.NewFingerprintID("fp-warn-2")
	require.NoError(t, err)
	fp4, err := finding.NewFingerprintID("fp-note-1")
	require.NoError(t, err)

	firstFinding, err := finding.NewFinding("pmd", "CriticalBug", finding.SeverityError, "src/A.java", 1, "critical bug", fp1)
	require.NoError(t, err)
	secondFinding, err := finding.NewFinding("pmd", "UnusedVar", finding.SeverityWarning, "src/B.java", 2, "unused var", fp2)
	require.NoError(t, err)
	f3, err := finding.NewFinding("pmd", "LongMethod", finding.SeverityWarning, "src/C.java", 3, "long method", fp3)
	require.NoError(t, err)
	f4, err := finding.NewFinding("pmd", "NamingConvention", finding.SeverityNote, "src/D.java", 4, "naming", fp4)
	require.NoError(t, err)

	fc, err := finding.NewContent(evidence.SubtypeCodeQuality, []finding.Finding{firstFinding, secondFinding, f3, f4})
	require.NoError(t, err)
	ev, err := evidence.NewEvidence(evidence.SubtypeCodeQuality, "pmd", fc, time.Now().UTC())
	require.NoError(t, err)
	return ev
}

func newTestVerdict(t *testing.T) verdict.Result {
	t.Helper()
	r1 := verdict.NewRuling(evidence.SubtypeCodeQuality, true, "0 errors found")
	r2 := verdict.NewRuling(evidence.SubtypeCoverage, true, "")
	v, err := verdict.Compose([]verdict.Ruling{r1, r2}, time.Now().UTC())
	require.NoError(t, err)
	return v
}

func mustRule(t *testing.T, subtype, strategy string, opts ...gatepolicy.RuleOption) gatepolicy.Rule {
	t.Helper()
	rule, err := gatepolicy.NewRule(subtype, strategy, opts...)
	require.NoError(t, err)
	return rule
}

func mustPolicy(t *testing.T, rules ...gatepolicy.Rule) gatepolicy.Policy {
	t.Helper()
	policy, err := gatepolicy.NewPolicy(rules)
	require.NoError(t, err)
	return policy
}

func zeroToleranceCodeQualityPolicy(t *testing.T) gatepolicy.Policy {
	t.Helper()
	return mustPolicy(t, mustRule(t, "code_quality", gatepolicy.StrategyZeroTolerance))
}
