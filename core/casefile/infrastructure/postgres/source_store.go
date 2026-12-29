package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"

	"github.com/usegavel/gavel/core/casefile/application/getsource"
	"github.com/usegavel/gavel/core/casefile/application/savesource"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

var (
	_ savesource.Store = (*SourceStore)(nil)
	_ getsource.Finder = (*SourceStore)(nil)
)

type SourceStore struct {
	db *database.DB
}

func NewSourceStore(db *database.DB) *SourceStore {
	return &SourceStore{db: db}
}

func (s *SourceStore) Save(ctx context.Context, tenantID tenant.TenantID, caseFileID casefilevo.CaseFileID, files []savesource.SourceFile) (err error) {
	transaction, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin the save of the source of case file %s: %w", caseFileID, err)
	}
	defer func() {
		if rollbackErr := transaction.Rollback(); rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
			err = errors.Join(err, fmt.Errorf("roll back the save of the source of case file %s: %w", caseFileID, rollbackErr))
		}
	}()

	var judged bool
	err = transaction.QueryRowContext(ctx,
		`SELECT COALESCE(verdict_outcome, '') <> '' FROM casefiles WHERE id = ? AND tenant_id = ? FOR SHARE`,
		caseFileID.String(), tenantID.String()).Scan(&judged)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: %s", casefileagg.ErrCaseFileNotFound, caseFileID)
	}
	if err != nil {
		return fmt.Errorf("check the case file %s before saving its source: %w", caseFileID, err)
	}
	if judged {
		return fmt.Errorf("%w: the source of a judged run is not changed: %s", casefileagg.ErrAlreadyJudged, caseFileID)
	}

	ordered := append([]savesource.SourceFile(nil), files...)
	sort.Slice(ordered, func(first, second int) bool { return ordered[first].Path.String() < ordered[second].Path.String() })
	for _, file := range ordered {
		_, err := transaction.ExecContext(ctx, `
			INSERT INTO casefile_sources (casefile_id, file_path, content)
			VALUES (?, ?, ?)
			ON CONFLICT (casefile_id, file_path) DO UPDATE SET content = EXCLUDED.content`,
			caseFileID.String(), file.Path.String(), []byte(file.Content))
		if err != nil {
			return fmt.Errorf("save the source %s of case file %s: %w", file.Path, caseFileID, err)
		}
	}
	if err := transaction.Commit(); err != nil {
		return fmt.Errorf("commit the source of case file %s: %w", caseFileID, err)
	}
	return nil
}

func (s *SourceStore) Find(ctx context.Context, tenantID tenant.TenantID, caseFileID casefilevo.CaseFileID, path casefilevo.SourcePath) (getsource.Result, error) {
	var (
		stored    bool
		content   []byte
		covered   sql.NullString
		uncovered sql.NullString
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT s.casefile_id IS NOT NULL, s.content, fc.covered_lines::text, fc.uncovered_lines::text
		FROM casefiles cf
		LEFT JOIN casefile_sources s ON s.casefile_id = cf.id AND s.file_path = ?
		LEFT JOIN casefile_file_coverage fc ON fc.casefile_id = cf.id AND fc.file_path = ?
		WHERE cf.id = ? AND cf.tenant_id = ?`,
		path.String(), path.String(), caseFileID.String(), tenantID.String()).Scan(&stored, &content, &covered, &uncovered)
	if errors.Is(err, sql.ErrNoRows) {
		return getsource.Result{}, fmt.Errorf("%w: %s", casefileagg.ErrCaseFileNotFound, caseFileID)
	}
	if err != nil {
		return getsource.Result{}, fmt.Errorf("read the source %s of case file %s: %w", path, caseFileID, err)
	}
	if !stored {
		return getsource.Result{}, fmt.Errorf("%w: %s in case file %s", getsource.ErrSourceNotFound, path, caseFileID)
	}
	result := getsource.Result{Content: string(content)}
	if !covered.Valid || !uncovered.Valid {
		return result, nil
	}
	coveredLines, err := parsePgArray(covered.String)
	if err != nil {
		return getsource.Result{}, database.Unreadable("covered lines of "+path.String()+" in case file "+caseFileID.String(), err)
	}
	uncoveredLines, err := parsePgArray(uncovered.String)
	if err != nil {
		return getsource.Result{}, database.Unreadable("uncovered lines of "+path.String()+" in case file "+caseFileID.String(), err)
	}
	result.Coverage = &getsource.Coverage{Covered: coveredLines, Uncovered: uncoveredLines}
	return result, nil
}
