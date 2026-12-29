package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	pleadingagg "github.com/usegavel/gavel/core/pleading/domain/aggregates"
	pleadingrepo "github.com/usegavel/gavel/core/pleading/domain/repositories"
	pleadingvo "github.com/usegavel/gavel/core/pleading/domain/valueobjects"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var _ pleadingrepo.PleadingRepository = (*Repository)(nil)

const numberConstraint = "pleadings_project_id_number_key"

type Repository struct {
	db *database.DB
}

func NewRepository(db *database.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Save(ctx context.Context, pleading pleadingagg.Pleading) error {
	if pleading.Version() == 0 {
		return r.insert(ctx, pleading)
	}
	return r.update(ctx, pleading)
}

func (r *Repository) insert(ctx context.Context, pleading pleadingagg.Pleading) error {
	proposal, run := pleading.Proposal(), pleading.Run()
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO pleadings (id, project_id, tenant_id, number, title, petitioner, source_branch, target_branch,
		                       commit_sha, run_branch, run_commit_seen_at, run_started_at, created_at, updated_at, version)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1)
	`,
		pleading.ID().UUID(), pleading.ProjectID().UUID(), pleading.TenantID().UUID(), pleading.Number().Int32(),
		proposal.Title().String(), proposal.Petitioner().String(), proposal.Source().String(), proposal.Target().String(),
		run.Commit().String(), run.Branch().String(), run.CommitSeenAt(), run.StartedAt(), pleading.FiledAt(), pleading.AmendedAt(),
	)
	if database.IsUniqueViolation(err, numberConstraint) {
		return fmt.Errorf("%w: number %d", pleadingagg.ErrNumberTaken, pleading.Number().Int())
	}
	if err != nil {
		return fmt.Errorf("insert pleading: %w", err)
	}
	return nil
}

func (r *Repository) update(ctx context.Context, pleading pleadingagg.Pleading) error {
	proposal, run := pleading.Proposal(), pleading.Run()
	result, err := r.db.ExecContext(ctx, `
		UPDATE pleadings SET
			title = ?, petitioner = ?, source_branch = ?, target_branch = ?,
			commit_sha = ?, run_branch = ?, run_commit_seen_at = ?, run_started_at = ?, updated_at = ?, version = version + 1
		WHERE id = ? AND tenant_id = ? AND version = ?
	`,
		proposal.Title().String(), proposal.Petitioner().String(), proposal.Source().String(), proposal.Target().String(),
		run.Commit().String(), run.Branch().String(), run.CommitSeenAt(), run.StartedAt(), pleading.AmendedAt(),
		pleading.ID().UUID(), pleading.TenantID().UUID(), pleading.Version(),
	)
	if err != nil {
		return fmt.Errorf("update pleading: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("update pleading: %w", err)
	}
	if affected == 0 {
		return fmt.Errorf("%w: number %d at version %d", pleadingagg.ErrConcurrentUpdate, pleading.Number().Int(), pleading.Version())
	}
	return nil
}

type storedPleading struct {
	id                                                               uuid.UUID
	title, petitioner, sourceBranch, targetBranch, commit, runBranch string
	runCommitSeenAt, runStartedAt, filedAt, amendedAt                time.Time
	version                                                          int
}

func (r *Repository) FindByNumber(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, number pleadingvo.Number) (pleadingagg.Pleading, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id, title, petitioner, source_branch, target_branch, commit_sha, run_branch, run_commit_seen_at, run_started_at, created_at, updated_at, version
		FROM pleadings WHERE tenant_id = ? AND project_id = ? AND number = ?
	`, tenantID.UUID(), projectID.UUID(), number.Int32())

	var stored storedPleading
	err := row.Scan(&stored.id, &stored.title, &stored.petitioner, &stored.sourceBranch, &stored.targetBranch, &stored.commit,
		&stored.runBranch, &stored.runCommitSeenAt, &stored.runStartedAt, &stored.filedAt, &stored.amendedAt, &stored.version)
	if errors.Is(err, sql.ErrNoRows) {
		return pleadingagg.Pleading{}, fmt.Errorf("%w: number %d", pleadingagg.ErrPleadingNotFound, number.Int())
	}
	if err != nil {
		return pleadingagg.Pleading{}, fmt.Errorf("scan pleading %d: %w", number.Int(), err)
	}
	return stored.rebuild(tenantID, projectID, number)
}

func (stored storedPleading) rebuild(tenantID tenant.TenantID, projectID projectvo.ProjectID, number pleadingvo.Number) (pleadingagg.Pleading, error) {
	rebuilt, err := stored.reconstitute(tenantID, projectID, number)
	if err != nil {
		return pleadingagg.Pleading{}, database.Unreadable(fmt.Sprintf("pleading %d of project %s", number.Int(), projectID), err)
	}
	return rebuilt, nil
}

func (stored storedPleading) reconstitute(tenantID tenant.TenantID, projectID projectvo.ProjectID, number pleadingvo.Number) (pleadingagg.Pleading, error) {
	proposal, err := proposalOf(stored)
	if err != nil {
		return pleadingagg.Pleading{}, fmt.Errorf("rebuild the proposal of pleading %d: %w", number.Int(), err)
	}
	commit, err := pleadingvo.NewCommit(stored.commit)
	if err != nil {
		return pleadingagg.Pleading{}, fmt.Errorf("rebuild the commit of pleading %d: %w", number.Int(), err)
	}
	runBranch, err := pleadingvo.NewRunBranch(stored.runBranch)
	if err != nil {
		return pleadingagg.Pleading{}, fmt.Errorf("rebuild the run branch of pleading %d: %w", number.Int(), err)
	}
	run, err := pleadingvo.NewJudgedRun(commit, runBranch, stored.runCommitSeenAt, stored.runStartedAt)
	if err != nil {
		return pleadingagg.Pleading{}, fmt.Errorf("rebuild the run of pleading %d: %w", number.Int(), err)
	}
	rebuilt, err := pleadingagg.ReconstitutePleading(pleadingvo.NewPleadingID(stored.id), tenantID, projectID, number, proposal, run, stored.filedAt, stored.amendedAt, stored.version)
	if err != nil {
		return pleadingagg.Pleading{}, fmt.Errorf("rebuild pleading %d: %w", number.Int(), err)
	}
	return rebuilt, nil
}

func proposalOf(stored storedPleading) (pleadingvo.Proposal, error) {
	title, err := pleadingvo.NewTitle(stored.title)
	if err != nil {
		return pleadingvo.Proposal{}, fmt.Errorf("title: %w", err)
	}
	petitioner, err := pleadingvo.NewPetitioner(stored.petitioner)
	if err != nil {
		return pleadingvo.Proposal{}, fmt.Errorf("petitioner: %w", err)
	}
	source, err := projectvo.NewBranch(stored.sourceBranch)
	if err != nil {
		return pleadingvo.Proposal{}, fmt.Errorf("source branch: %w", err)
	}
	target, err := projectvo.NewBranch(stored.targetBranch)
	if err != nil {
		return pleadingvo.Proposal{}, fmt.Errorf("target branch: %w", err)
	}
	proposal, err := pleadingvo.NewProposal(title, petitioner, source, target)
	if err != nil {
		return pleadingvo.Proposal{}, fmt.Errorf("proposal: %w", err)
	}
	return proposal, nil
}
