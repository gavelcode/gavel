package postgres

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/latestanalyses"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var _ latestanalyses.Finder = (*LatestAnalysisFinder)(nil)

type LatestAnalysisFinder struct {
	db *database.DB
}

func NewLatestAnalysisFinder(db *database.DB) *LatestAnalysisFinder {
	return &LatestAnalysisFinder{db: db}
}

func (f *LatestAnalysisFinder) LatestAnalyses(ctx context.Context, tenantID tenant.TenantID, projectIDs []projectvo.ProjectID) (analyses map[string]latestanalyses.Analysis, err error) {
	analyses = make(map[string]latestanalyses.Analysis, len(projectIDs))
	if len(projectIDs) == 0 {
		return analyses, nil
	}

	args := make([]any, 0, len(projectIDs)+1)
	args = append(args, tenantID.UUID())
	for _, projectID := range projectIDs {
		args = append(args, projectID.String())
	}

	rows, err := f.db.QueryContext(ctx, `
		WITH latest AS (
		    SELECT c.id, c.project_id, c.verdict_outcome, c.total_findings,
		           ROW_NUMBER() OVER (
		               PARTITION BY c.project_id
		               ORDER BY c.started_at DESC, c.created_at DESC, c.id
		           ) AS recency
		    FROM casefiles c
		    WHERE c.tenant_id = ? AND c.verdict_outcome IS NOT NULL AND c.verdict_outcome <> '' AND c.project_id IN (`+placeholders(len(projectIDs))+`)
		)
		SELECT l.project_id, l.verdict_outcome, l.total_findings, f.severity, COUNT(f.id)
		FROM latest l
		LEFT JOIN findings f ON f.casefile_id = l.id AND `+firstReportOfEachFingerprint+`
		WHERE l.recency = 1
		GROUP BY l.project_id, l.verdict_outcome, l.total_findings, f.severity
	`, args...)
	if err != nil {
		return nil, fmt.Errorf("query latest analyses: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			analyses, err = nil, fmt.Errorf("close latest analyses: %w", closeErr)
		}
	}()

	for rows.Next() {
		var projectID string
		var verdict, severity sql.NullString
		var total sql.NullInt64
		var count int
		if err := rows.Scan(&projectID, &verdict, &total, &severity, &count); err != nil {
			return nil, fmt.Errorf("scan latest analysis: %w", err)
		}
		analysis, seen := analyses[projectID]
		if !seen {
			analysis = latestanalyses.Analysis{
				Verdict:        verdict.String,
				TotalFindings:  int(total.Int64),
				SeverityCounts: make(map[string]int),
			}
		}
		if severity.Valid {
			analysis.SeverityCounts[severity.String] = count
		}
		analyses[projectID] = analysis
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read latest analyses: %w", err)
	}
	return analyses, nil
}
