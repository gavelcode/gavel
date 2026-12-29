package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/casefile/application/latestverdicts"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var _ latestverdicts.Finder = (*LatestVerdictFinder)(nil)

const (
	latestCaseFilesOfCommits = `
		WITH latest AS (
		    SELECT c.id, c.project_id, c.commit_sha, c.branch, c.started_at, c.commit_seen_at, c.verdict_outcome, %s AS ruling_subtypes,
		           ROW_NUMBER() OVER (
		               PARTITION BY c.project_id, c.commit_sha, c.branch
		               ORDER BY %s
		           ) AS recency
		    FROM casefiles c
		    WHERE c.tenant_id = ? AND %s AND (%s)
		)
		`
	verdictsOnly = `
		SELECT l.id, l.project_id, l.commit_sha, l.branch, l.started_at, l.commit_seen_at, l.verdict_outcome, l.ruling_subtypes, NULL, NULL, NULL, NULL
		FROM latest l
		WHERE l.recency = 1
	`
	verdictsWithRulings = `
		SELECT l.id, l.project_id, l.commit_sha, l.branch, l.started_at, l.commit_seen_at, l.verdict_outcome, l.ruling_subtypes, r.subtype, r.state, r.detail, r.conditions
		FROM latest l
		LEFT JOIN rulings r ON r.casefile_id = l.id
		WHERE l.recency = 1
		ORDER BY l.project_id, l.commit_sha, l.branch, r.sort_order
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

	args := make([]any, 0, 1+3*len(commits))
	args = append(args, tenantID.UUID())
	pairs := make([]string, 0, len(commits))
	for _, commit := range commits {
		pairs = append(pairs, "(c.project_id = ? AND c.commit_sha = ? AND c.branch = ?)")
		args = append(args, commit.ProjectID.UUID(), commit.CommitSHA, commit.Branch.String())
	}
	statement := fmt.Sprintf(latestCaseFilesOfCommits, rulingSubtypesOf("c"), newestRunFirst("c"), runThatIsTheStateOfTheProject, strings.Join(pairs, " OR "))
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
		var caseFileID, projectID, commitSHA, branchName, startedAtText, commitSeenAtText string
		var outcome, subtype, state, detail sql.NullString
		var rulingSubtypes string
		var conditionsJSON *string
		if err := rows.Scan(&caseFileID, &projectID, &commitSHA, &branchName, &startedAtText, &commitSeenAtText, &outcome, &rulingSubtypes, &subtype, &state, &detail, &conditionsJSON); err != nil {
			return nil, fmt.Errorf("scan latest verdict: %w", err)
		}
		branch, err := casefilevo.NewBranch(branchName)
		if err != nil {
			return nil, database.Unreadable("case file "+caseFileID, fmt.Errorf("branch: %w", err))
		}
		startedAt, err := database.ParseTime(startedAtText)
		if err != nil {
			return nil, database.Unreadable("case file "+caseFileID, fmt.Errorf("started_at: %w", err))
		}
		commitSeenAt, err := database.ParseTime(commitSeenAtText)
		if err != nil {
			return nil, database.Unreadable("case file "+caseFileID, fmt.Errorf("commit_seen_at: %w", err))
		}
		parsed, err := projectvo.ParseProjectID(projectID)
		if err != nil {
			return nil, database.Unreadable("case file "+caseFileID, fmt.Errorf("project id: %w", err))
		}
		key := latestverdicts.ProjectCommit{ProjectID: parsed, CommitSHA: commitSHA, Branch: branch}
		verdict := verdicts[key]
		verdict.Outcome = outcome.String
		verdict.JudgedByGate, err = judgedByGate(rulingSubtypes)
		if err != nil {
			return nil, err
		}
		verdict.CaseFileID = caseFileID
		verdict.StartedAt = startedAt
		verdict.CommitSeenAt = commitSeenAt
		if subtype.Valid {
			conditions, err := conditionViewsFrom(conditionsJSON)
			if err != nil {
				return nil, database.Unreadable("case file "+caseFileID, fmt.Errorf("ruling conditions: %w", err))
			}
			verdict.Rulings = append(verdict.Rulings, latestverdicts.Ruling{Subtype: subtype.String, State: state.String, Detail: detail.String, Conditions: conditions})
		}
		verdicts[key] = verdict
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read latest verdicts: %w", err)
	}
	return verdicts, nil
}
