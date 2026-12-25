package database_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

func TestIsUniqueViolation(t *testing.T) {
	violation := &pgconn.PgError{Code: "23505", ConstraintName: "projects_tenant_key_key"}
	foreignKey := &pgconn.PgError{Code: "23503", ConstraintName: "projects_tenant_key_key"}

	tests := []struct {
		name       string
		err        error
		constraint string
		want       bool
	}{
		{"matching constraint", violation, "projects_tenant_key_key", true},
		{"wrapped", fmt.Errorf("save: %w", violation), "projects_tenant_key_key", true},
		{"other constraint", violation, "iam_tenants_slug_key", false},
		{"any constraint", violation, "", true},
		{"other sqlstate", foreignKey, "projects_tenant_key_key", false},
		{"not a postgres error", errors.New("boom"), "", false},
		{"nil", nil, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, database.IsUniqueViolation(tt.err, tt.constraint))
		})
	}
}

func TestIsUnstorableText(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"invalid byte sequence", &pgconn.PgError{Code: "22021"}, true},
		{"nul inside jsonb", &pgconn.PgError{Code: "22P05"}, true},
		{"wrapped", fmt.Errorf("save: %w", &pgconn.PgError{Code: "22021"}), true},
		{"other sqlstate", &pgconn.PgError{Code: "23505"}, false},
		{"not a postgres error", errors.New("boom"), false},
		{"nil", nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, database.IsUnstorableText(tt.err))
		})
	}
}
