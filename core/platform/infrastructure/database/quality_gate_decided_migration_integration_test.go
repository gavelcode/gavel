package database_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	projectpostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
)

const qualityGateDecidedDatabase = "test_quality_gate_decided_migration"

func TestProjectsFromBeforeHaveTheirGateDecidedWhereTheyHadRules(t *testing.T) {
	ctx := context.Background()
	migrated, provider := migratingDatabase(t, qualityGateDecidedDatabase)
	_, err := provider.UpTo(ctx, 29)
	require.NoError(t, err)
	tenantID := uuid.MustParse("aaaaaaaa-0000-0000-0000-000000000033")
	insertTenantWithProject(t, migrated.DB, tenantID, uuid.MustParse("aaaaaaaa-0000-0000-0000-0000000000a1"), "with-rules")
	for slug, projectID := range map[string]uuid.UUID{
		"partial-counts": uuid.MustParse("aaaaaaaa-0000-0000-0000-0000000000a2"),
		"no-rules":       uuid.MustParse("aaaaaaaa-0000-0000-0000-0000000000a3"),
	} {
		_, err = migrated.DB.ExecContext(ctx, `INSERT INTO projects (id, key, name, tenant_id) VALUES ($1, $2, $2, $3)`, projectID, slug, tenantID)
		require.NoError(t, err)
	}
	_, err = migrated.DB.ExecContext(ctx, `UPDATE projects SET target_pattern = '//...' WHERE tenant_id = $1`, tenantID)
	require.NoError(t, err)
	_, err = migrated.DB.ExecContext(ctx,
		`INSERT INTO project_quality_gate_rules (project_id, subtype, strategy_type, strategy_params, sort_order)
		 VALUES ($1, 'code_quality', 'zero_tolerance', '{}', 0), ($2, 'code_quality', 'count_by_severity', '{"maxWarning":5}', 0)`,
		uuid.MustParse("aaaaaaaa-0000-0000-0000-0000000000a1"), uuid.MustParse("aaaaaaaa-0000-0000-0000-0000000000a2"))
	require.NoError(t, err)

	_, err = provider.UpTo(ctx, 33)
	require.NoError(t, err)

	repository := projectpostgres.NewRepository(migrated)
	decided := map[string]bool{}
	for slug, id := range map[string]string{
		"with-rules":     "aaaaaaaa-0000-0000-0000-0000000000a1",
		"partial-counts": "aaaaaaaa-0000-0000-0000-0000000000a2",
		"no-rules":       "aaaaaaaa-0000-0000-0000-0000000000a3",
	} {
		projectID, parseErr := projectvo.ParseProjectID(id)
		require.NoError(t, parseErr)
		found, findErr := repository.FindByID(ctx, tenant.NewTenantID(tenantID), projectID)
		require.NoError(t, findErr, "%s is read again", slug)
		decided[slug] = found.GateDecided()
		if slug == "partial-counts" {
			require.Len(t, found.GatePolicy().Rules(), 1)
			assert.Equal(t, map[string]float64{"maxError": 0, "maxWarning": 5, "maxNote": 0}, found.GatePolicy().Rules()[0].Thresholds())
		}
	}
	assert.Equal(t, map[string]bool{"with-rules": true, "partial-counts": true, "no-rules": false}, decided)
}
