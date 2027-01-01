package database_test

import (
	"database/sql"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const rustCoverageMigrationDatabase = "test_rust_coverage_migration"

func TestABaselineCoverageThatListsARustFileIsClearedAndTheOthersAreKept(t *testing.T) {
	ctx := t.Context()
	migrated, provider := migratingDatabase(t, rustCoverageMigrationDatabase)
	_, err := provider.UpTo(ctx, 43)
	require.NoError(t, err)
	tenantID := uuid.MustParse("99999999-0000-0000-0000-000000000044")
	scope := `{"pattern":"//a/..."}`
	baselines := map[string]struct {
		project uuid.UUID
		byFile  any
		cleared bool
	}{
		"rust":        {uuid.MustParse("99999999-0000-0000-0000-0000000000f1"), `[{"file_path":"a/src/lib.rs","covered":[1],"uncovered":[2]}]`, true},
		"rust mixed":  {uuid.MustParse("99999999-0000-0000-0000-0000000000f2"), `[{"file_path":"a.go","covered":[1]},{"file_path":"b/x.rs","covered":[1]}]`, true},
		"go":          {uuid.MustParse("99999999-0000-0000-0000-0000000000f3"), `[{"file_path":"a.go","covered":[1],"uncovered":[2]}]`, false},
		"rs in name":  {uuid.MustParse("99999999-0000-0000-0000-0000000000f4"), `[{"file_path":"a/rs/main.go","covered":[1]},{"file_path":"a/x.rsx","covered":[1]}]`, false},
		"no files":    {uuid.MustParse("99999999-0000-0000-0000-0000000000f5"), nil, false},
		"empty files": {uuid.MustParse("99999999-0000-0000-0000-0000000000f6"), `[]`, false},
	}
	insertTenantWithProject(t, migrated.DB, tenantID, baselines["rust"].project, "rc1")
	for name, each := range baselines {
		if name != "rust" {
			_, err = migrated.DB.ExecContext(ctx, `INSERT INTO projects (id, key, name, tenant_id) VALUES ($1, $2, $2, $3)`, each.project, each.project.String(), tenantID)
			require.NoError(t, err)
		}
		_, err = migrated.DB.ExecContext(ctx,
			`INSERT INTO project_baselines (project_id, branch, tenant_id, fingerprints, arch_ids, coverage_percent, coverage_by_file, coverage_scope)
			 VALUES ($1, 'main', $2, '{}', '[]', 71.5, $3, $4)`, each.project, tenantID, each.byFile, scope)
		require.NoError(t, err)
	}

	_, err = provider.UpTo(ctx, 44)
	require.NoError(t, err)

	for name, each := range baselines {
		var percent sql.NullFloat64
		var byFile, kept sql.NullString
		require.NoError(t, migrated.DB.QueryRowContext(ctx,
			`SELECT coverage_percent, coverage_by_file::text, coverage_scope::text FROM project_baselines WHERE project_id = $1`, each.project).
			Scan(&percent, &byFile, &kept))
		assert.Equal(t, !each.cleared, percent.Valid, name)
		if each.cleared {
			assert.False(t, byFile.Valid, name)
		}
		assert.JSONEq(t, scope, kept.String, name)
	}
}
