package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/getfilecoverage"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

var _ getfilecoverage.Finder = (*FileCoverageStore)(nil)

type FileCoverageStore struct {
	db *database.DB
}

func NewFileCoverageStore(db *database.DB) *FileCoverageStore {
	return &FileCoverageStore{db: db}
}

func (s *FileCoverageStore) Save(ctx context.Context, caseFileID casefilevo.CaseFileID, entries []evidencedto.FileCoverage) error {
	return s.store(ctx, caseFileID, entries, `
			ON CONFLICT (casefile_id, file_path) DO UPDATE SET
				covered_lines = EXCLUDED.covered_lines,
				uncovered_lines = EXCLUDED.uncovered_lines`)
}

func (s *FileCoverageStore) SaveMissing(ctx context.Context, caseFileID casefilevo.CaseFileID, entries []evidencedto.FileCoverage) error {
	return s.store(ctx, caseFileID, entries, `
			ON CONFLICT (casefile_id, file_path) DO NOTHING`)
}

func (s *FileCoverageStore) store(ctx context.Context, caseFileID casefilevo.CaseFileID, entries []evidencedto.FileCoverage, onConflict string) error {
	if len(entries) == 0 {
		return nil
	}
	transaction, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = transaction.Rollback() }()

	for _, entry := range entries {
		_, err := transaction.ExecContext(ctx, `
			INSERT INTO casefile_file_coverage (casefile_id, file_path, covered_lines, uncovered_lines)
			VALUES (?, ?, ?::integer[], ?::integer[])`+onConflict,
			caseFileID.String(), entry.FilePath, formatPgArray(entry.Covered), formatPgArray(entry.Uncovered))
		if err != nil {
			return fmt.Errorf("upsert file coverage %s: %w", entry.FilePath, err)
		}
	}
	return transaction.Commit()
}

func (s *FileCoverageStore) Find(ctx context.Context, tenantID tenant.TenantID, caseFileID casefilevo.CaseFileID, filePath string) (getfilecoverage.Result, error) {
	var coveredStr, uncoveredStr string
	err := s.db.QueryRowContext(ctx, `
		SELECT fc.covered_lines::text, fc.uncovered_lines::text
		FROM casefile_file_coverage fc
		JOIN casefiles cf ON cf.id = fc.casefile_id
		WHERE fc.casefile_id = ? AND fc.file_path = ? AND cf.tenant_id = ?
	`, caseFileID.String(), filePath, tenantID.String()).Scan(&coveredStr, &uncoveredStr)
	if errors.Is(err, sql.ErrNoRows) {
		return getfilecoverage.Result{}, nil
	}
	if err != nil {
		return getfilecoverage.Result{}, fmt.Errorf("fetch file coverage: %w", err)
	}
	covered, err := parsePgArray(coveredStr)
	if err != nil {
		return getfilecoverage.Result{}, fmt.Errorf("parse covered_lines: %w", err)
	}
	uncovered, err := parsePgArray(uncoveredStr)
	if err != nil {
		return getfilecoverage.Result{}, fmt.Errorf("parse uncovered_lines: %w", err)
	}
	return getfilecoverage.Result{Found: true, Covered: covered, Uncovered: uncovered}, nil
}

func formatPgArray(ints []int) string {
	if len(ints) == 0 {
		return "{}"
	}
	parts := make([]string, len(ints))
	for i, v := range ints {
		parts[i] = strconv.Itoa(v)
	}
	return "{" + strings.Join(parts, ",") + "}"
}

func parsePgArray(s string) ([]int, error) {
	s = strings.TrimSpace(s)
	if s == "{}" || s == "" {
		return nil, nil
	}
	inner := strings.Trim(s, "{}")
	parts := strings.Split(inner, ",")
	result := make([]int, 0, len(parts))
	for _, p := range parts {
		v, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil {
			return nil, fmt.Errorf("parse array element %q: %w", p, err)
		}
		result = append(result, v)
	}
	return result, nil
}
