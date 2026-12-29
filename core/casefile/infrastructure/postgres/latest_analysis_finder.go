package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/casefile/application/latestanalyses"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

var _ latestanalyses.Finder = (*LatestAnalysisFinder)(nil)

type LatestAnalysisFinder struct {
	db *database.DB
}

func NewLatestAnalysisFinder(db *database.DB) *LatestAnalysisFinder {
	return &LatestAnalysisFinder{db: db}
}

func (f *LatestAnalysisFinder) LatestAnalyses(ctx context.Context, tenantID tenant.TenantID, followed []latestanalyses.ProjectBranch) (analyses map[string]latestanalyses.Analysis, err error) {
	analyses = make(map[string]latestanalyses.Analysis, len(followed))
	if len(followed) == 0 {
		return analyses, nil
	}

	projects := make([]followedProject, 0, len(followed))
	for _, pair := range followed {
		project, err := followedProjectOf(pair.ProjectID(), pair.Branch(), pair.Former())
		if err != nil {
			return nil, err
		}
		projects = append(projects, project)
	}
	shown, err := shownBranchesOf(ctx, f.db, tenantID, projects)
	if err != nil {
		return nil, err
	}
	if len(shown) == 0 {
		return analyses, nil
	}
	args := make([]any, 0, 2*len(shown)+1)
	args = append(args, tenantID.UUID())
	conditions := make([]string, 0, len(shown))
	for _, project := range projects {
		if found, ok := shown[project.projectID.String()]; ok {
			conditions = append(conditions, "(c.project_id = ? AND c.branch = ?)")
			args = append(args, project.projectID.String(), found.Branch().String())
		}
	}

	rows, err := f.db.QueryContext(ctx, `
		WITH latest AS (
		    SELECT c.id, c.project_id, c.verdict_outcome, c.total_findings, `+rulingSubtypesOf("c")+` AS ruling_subtypes,
		           ROW_NUMBER() OVER (
		               PARTITION BY c.project_id
		               ORDER BY `+newestSeenCommitFirst("c")+`
		           ) AS recency
		    FROM casefiles c
		    WHERE c.tenant_id = ? AND `+runThatIsTheStateOfTheProject+` AND (`+strings.Join(conditions, " OR ")+`)
		)
		SELECT l.project_id, l.verdict_outcome, l.total_findings, l.ruling_subtypes, f.severity, COUNT(f.id)
		FROM latest l
		LEFT JOIN findings f ON f.casefile_id = l.id AND `+reportThatStands+`
		WHERE l.recency = 1
		GROUP BY l.project_id, l.verdict_outcome, l.total_findings, l.ruling_subtypes, f.severity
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
		var rulingSubtypes string
		var count int
		if err := rows.Scan(&projectID, &verdict, &total, &rulingSubtypes, &severity, &count); err != nil {
			return nil, fmt.Errorf("scan latest analysis: %w", err)
		}
		analysis, seen := analyses[projectID]
		if !seen {
			judged, err := judgedByGate(rulingSubtypes)
			if err != nil {
				return nil, err
			}
			analysis = latestanalyses.Analysis{
				Branch:         shown[projectID].Branch().String(),
				StandsIn:       shown[projectID].StandsIn(),
				Verdict:        verdict.String,
				JudgedByGate:   judged,
				TotalFindings:  findingsCountOf(total),
				SeverityCounts: make(map[string]int),
			}
		}
		if severity.Valid && analysis.TotalFindings != nil {
			analysis.SeverityCounts[severity.String] = count
		}
		analyses[projectID] = analysis
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read latest analyses: %w", err)
	}
	return analyses, nil
}
