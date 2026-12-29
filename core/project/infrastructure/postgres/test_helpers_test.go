package postgres_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
)

var testTenantID = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

func setupDB(t *testing.T) *database.DB {
	t.Helper()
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
