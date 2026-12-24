package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/casefile/application/latestverdicts"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var _ latestverdicts.Finder = (*LatestVerdictFinder)(nil)

const (
	latestCaseFilesOfCommits = `
		WITH latest AS (
		    SELECT c.id, c.project_id, c.commit_sha, c.verdict_outcome,
		           ROW_NUMBER() OVER (
		               PARTITION BY c.project_id, c.commit_sha
		               ORDER BY c.started_at DESC, c.created_at DESC, c.id
		           ) AS recency
		    FROM casefiles c
		    WHERE c.tenant_id = ? AND c.verdict_outcome IS NOT NULL AND c.verdict_outcome <> '' AND (%s)
		)
		`
	verdictsOnly = `
		SELECT l.project_id, l.commit_sha, l.verdict_outcome, NULL, NULL, NULL, NULL
		FROM latest l
		WHERE l.recency = 1
	`
	verdictsWithRulings = `
		SELECT l.project_id, l.commit_sha, l.verdict_outcome, r.subtype, r.passed, r.detail, r.conditions
		FROM latest l
		LEFT JOIN rulings r ON r.casefile_id = l.id
		WHERE l.recency = 1
		ORDER BY l.project_id, l.commit_sha, r.sort_order
	`
)

type LatestVerdictFinder struct {
	db *database.DB
}

func NewLatestVerdictFinder(db *database.DB) *LatestVerdictFinder {
	return &LatestVerdictFinder{db: db}
}

func (f *LatestVerdictFinder) LatestVerdicts(ctx context.Context, tenantID tenant.TenantID, commits []latestverdicts.ProjectCommit, withRulings bool) (verdicts map[latestverdicts.ProjectCommit]latestverdicts.Verdict, err error) {
	verdicts = make(map[latestverdicts.ProjectCommit]latestverdicts.Verdict, len(commits))
	if len(commits) == 0 {
		return verdicts, nil
	}

	args := make([]any, 0, 1+2*len(commits))
	args = append(args, tenantID.UUID())
	pairs := make([]string, 0, len(commits))
	for _, commit := range commits {
		pairs = append(pairs, "(c.project_id = ? AND c.commit_sha = ?)")
		args = append(args, commit.ProjectID.UUID(), commit.CommitSHA)
	}
	statement := fmt.Sprintf(latestCaseFilesOfCommits, strings.Join(pairs, " OR "))
	if withRulings {
		statement += verdictsWithRulings
	} else {
		statement += verdictsOnly
	}

	rows, err := f.db.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, fmt.Errorf("query latest verdicts: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			verdicts, err = nil, fmt.Errorf("close latest verdicts: %w", closeErr)
		}
	}()

	for rows.Next() {
		var projectID, commitSHA string
		var outcome, subtype, detail sql.NullString
		var passed sql.NullInt64
		var conditionsJSON *string
		if err := rows.Scan(&projectID, &commitSHA, &outcome, &subtype, &passed, &detail, &conditionsJSON); err != nil {
			return nil, fmt.Errorf("scan latest verdict: %w", err)
		}
		parsed, err := projectvo.ParseProjectID(projectID)
		if err != nil {
			return nil, fmt.Errorf("read the project of a latest verdict: %w", err)
		}
		key := latestverdicts.ProjectCommit{ProjectID: parsed, CommitSHA: commitSHA}
		verdict := verdicts[key]
		verdict.Outcome = outcome.String
		if subtype.Valid {
			conditions, err := conditionViewsFrom(conditionsJSON)
			if err != nil {
				return nil, fmt.Errorf("read conditions of a latest verdict: %w", err)
			}
			verdict.Rulings = append(verdict.Rulings, latestverdicts.Ruling{Subtype: subtype.String, Passed: passed.Int64 != 0, Detail: detail.String, Conditions: conditions})
		}
		verdicts[key] = verdict
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read latest verdicts: %w", err)
	}
	return verdicts, nil
}
