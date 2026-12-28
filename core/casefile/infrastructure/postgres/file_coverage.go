package postgres

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

type FileCoverageStore struct {
	db *database.DB
}

func NewFileCoverageStore(db *database.DB) *FileCoverageStore {
	return &FileCoverageStore{db: db}
}

func (s *FileCoverageStore) Save(ctx context.Context, caseFileID casefilevo.CaseFileID, entries []ingestevidence.CoveredFile) error {
	return s.inTransaction(ctx, caseFileID, entries, mergeFileCoverage)
}

func (s *FileCoverageStore) SaveMissing(ctx context.Context, caseFileID casefilevo.CaseFileID, entries []ingestevidence.CoveredFile) error {
	return s.inTransaction(ctx, caseFileID, entries, func(ctx context.Context, transaction *database.Tx, caseFileID casefilevo.CaseFileID, entry ingestevidence.CoveredFile) error {
		_, err := insertFileCoverage(ctx, transaction, caseFileID, entry)
		return err
	})
}

func (s *FileCoverageStore) inTransaction(ctx context.Context, caseFileID casefilevo.CaseFileID, entries []ingestevidence.CoveredFile, write func(context.Context, *database.Tx, casefilevo.CaseFileID, ingestevidence.CoveredFile) error) error {
	if len(entries) == 0 {
		return nil
	}
	ordered := slices.Clone(entries)
	sort.SliceStable(ordered, func(first, second int) bool { return ordered[first].Path.String() < ordered[second].Path.String() })
	transaction, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin the save of the file coverage of case file %s: %w", caseFileID, err)
	}
	defer func() { _ = transaction.Rollback() }()

	for _, entry := range ordered {
		if err := write(ctx, transaction, caseFileID, entry); err != nil {
			return err
		}
	}
	if err := transaction.Commit(); err != nil {
		return fmt.Errorf("commit the file coverage of case file %s: %w", caseFileID, err)
	}
	return nil
}

func insertFileCoverage(ctx context.Context, transaction *database.Tx, caseFileID casefilevo.CaseFileID, entry ingestevidence.CoveredFile) (bool, error) {
	result, err := transaction.ExecContext(ctx, `
		INSERT INTO casefile_file_coverage (casefile_id, file_path, covered_lines, uncovered_lines)
		VALUES (?, ?, ?::integer[], ?::integer[])
		ON CONFLICT (casefile_id, file_path) DO NOTHING`,
		caseFileID.String(), entry.Path.String(), formatPgArray(entry.Lines.Covered()), formatPgArray(entry.Lines.Uncovered()))
	if err != nil {
		return false, fmt.Errorf("upsert file coverage %s of case file %s: %w", entry.Path, caseFileID, err)
	}
	inserted, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("count the file coverage %s inserted for case file %s: %w", entry.Path, caseFileID, err)
	}
	return inserted > 0, nil
}

func mergeFileCoverage(ctx context.Context, transaction *database.Tx, caseFileID casefilevo.CaseFileID, entry ingestevidence.CoveredFile) error {
	inserted, err := insertFileCoverage(ctx, transaction, caseFileID, entry)
	if err != nil || inserted {
		return err
	}
	var covered, uncovered string
	err = transaction.QueryRowContext(ctx, `
		SELECT covered_lines::text, uncovered_lines::text
		FROM casefile_file_coverage
		WHERE casefile_id = ? AND file_path = ?
		FOR UPDATE`,
		caseFileID.String(), entry.Path.String()).Scan(&covered, &uncovered)
	if err != nil {
		return fmt.Errorf("lock the file coverage %s of case file %s: %w", entry.Path, caseFileID, err)
	}
	stored, err := fileLinesOf(covered, uncovered)
	if err != nil {
		return database.Unreadable("file coverage "+entry.Path.String()+" of case file "+caseFileID.String(), err)
	}
	merged := stored.Merge(entry.Lines)
	if merged.Equal(stored) {
		return nil
	}
	_, err = transaction.ExecContext(ctx, `
		UPDATE casefile_file_coverage
		SET covered_lines = ?::integer[], uncovered_lines = ?::integer[]
		WHERE casefile_id = ? AND file_path = ?`,
		formatPgArray(merged.Covered()), formatPgArray(merged.Uncovered()), caseFileID.String(), entry.Path.String())
	if err != nil {
		return fmt.Errorf("merge the file coverage %s of case file %s: %w", entry.Path, caseFileID, err)
	}
	return nil
}

func fileLinesOf(covered, uncovered string) (coverage.FileLines, error) {
	coveredLines, err := parsePgArray(covered)
	if err != nil {
		return coverage.FileLines{}, fmt.Errorf("covered lines: %w", err)
	}
	uncoveredLines, err := parsePgArray(uncovered)
	if err != nil {
		return coverage.FileLines{}, fmt.Errorf("uncovered lines: %w", err)
	}
	lines, err := coverage.NewFileLines(coveredLines, uncoveredLines)
	if err != nil {
		return coverage.FileLines{}, fmt.Errorf("lines: %w", err)
	}
	return lines, nil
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
