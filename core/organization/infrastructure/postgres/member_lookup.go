package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/usegavel/gavel/core/organization/application/memberbyemail"
	"github.com/usegavel/gavel/core/organization/application/memberbyid"
	"github.com/usegavel/gavel/core/organization/application/memberbyslug"
	"github.com/usegavel/gavel/core/organization/application/memberview"
	"github.com/usegavel/gavel/core/organization/application/population"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/admittance"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

var (
	_ memberbyemail.Finder = (*MemberLookup)(nil)
	_ memberbyid.Finder    = (*MemberLookup)(nil)
	_ memberbyslug.Finder  = (*MemberLookup)(nil)
	_ population.Finder    = (*MemberLookup)(nil)
)

const memberColumns = `
	SELECT u.id, u.tenant_id, u.email, u.display_name, u.role, u.is_active, u.pending, u.active_since,
	       t.display_name, t.status, t.active_since
	FROM iam_users u
	JOIN iam_tenants t ON t.id = u.tenant_id
`

type MemberLookup struct {
	db *database.DB
}

func NewMemberLookup(db *database.DB) *MemberLookup {
	return &MemberLookup{db: db}
}

func (l *MemberLookup) ByID(ctx context.Context, userID uservo.UserID) (memberview.Member, error) {
	return l.one(ctx, l.db, `WHERE u.id = ?`, userID.UUID())
}

func (l *MemberLookup) ByTenantAndEmail(ctx context.Context, tenantID tenantvo.TenantID, email uservo.Email) (memberview.Member, error) {
	return l.one(ctx, l.db, `WHERE u.tenant_id = ? AND u.email = ?`, tenantID.UUID(), email.String())
}

func (l *MemberLookup) BySlugAndEmail(ctx context.Context, slug tenantvo.Slug, email uservo.Email) (memberview.Member, error) {
	var found memberview.Member
	err := database.ReadInOneView(ctx, l.db, "a member of an organization", func(transaction *database.Tx) error {
		var err error
		found, err = l.one(ctx, transaction, `WHERE t.slug = ? AND u.email = ?`, slug.String(), email.String())
		if !errors.Is(err, memberview.ErrUserNotFound) {
			return err
		}
		var organization uuid.UUID
		if scanErr := transaction.QueryRowContext(ctx, `SELECT id FROM iam_tenants WHERE slug = ?`, slug.String()).Scan(&organization); scanErr != nil {
			if errors.Is(scanErr, sql.ErrNoRows) {
				return fmt.Errorf("%w: %s", memberview.ErrTenantNotFound, slug)
			}
			return fmt.Errorf("find the organization of a member: %w", scanErr)
		}
		return err
	})
	if err != nil {
		return memberview.Member{}, fmt.Errorf("find the member of organization %s: %w", slug, err)
	}
	return found, nil
}

func (l *MemberLookup) Population(ctx context.Context, slug tenantvo.Slug) (population.Result, error) {
	var organization uuid.UUID
	var members int
	err := l.db.QueryRowContext(ctx, `
		SELECT t.id, COUNT(u.id)
		FROM iam_tenants t
		LEFT JOIN iam_users u ON u.tenant_id = t.id
		WHERE t.slug = ?
		GROUP BY t.id
	`, slug.String()).Scan(&organization, &members)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return population.Result{}, fmt.Errorf("%w: %s", memberview.ErrTenantNotFound, slug)
		}
		return population.Result{}, fmt.Errorf("count the people of organization %s: %w", slug, err)
	}
	return population.Result{TenantID: tenantvo.NewTenantID(organization).String(), Members: members}, nil
}

type rowReader interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func (l *MemberLookup) one(ctx context.Context, reader rowReader, where string, args ...any) (memberview.Member, error) {
	var userID, tenantID uuid.UUID
	var email, personName, role, organizationName, status string
	var personActive, pending bool
	var personSince, organizationSince sql.NullTime
	err := reader.QueryRowContext(ctx, memberColumns+where, args...).Scan(
		&userID, &tenantID, &email, &personName, &role, &personActive, &pending, &personSince,
		&organizationName, &status, &organizationSince)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return memberview.Member{}, fmt.Errorf("%w", memberview.ErrUserNotFound)
		}
		return memberview.Member{}, fmt.Errorf("scan member: %w", err)
	}
	what := "user " + userID.String()
	parsedEmail, err := uservo.ReconstituteEmail(email)
	if err != nil {
		return memberview.Member{}, database.Unreadable(what, fmt.Errorf("email: %w", err))
	}
	parsedName, err := uservo.ReconstituteDisplayName(personName)
	if err != nil {
		return memberview.Member{}, database.Unreadable(what, fmt.Errorf("display name: %w", err))
	}
	parsedRole, err := uservo.NewRole(role)
	if err != nil {
		return memberview.Member{}, database.Unreadable(what, fmt.Errorf("role: %w", err))
	}
	parsedOrganization, err := tenantvo.NewDisplayName(organizationName)
	if err != nil {
		return memberview.Member{}, database.Unreadable("organization "+tenantID.String(), fmt.Errorf("display name: %w", err))
	}
	parsedStatus, err := tenantvo.NewStatus(status)
	if err != nil {
		return memberview.Member{}, database.Unreadable("organization "+tenantID.String(), fmt.Errorf("status: %w", err))
	}
	if !personSince.Valid || personSince.Time.IsZero() {
		return memberview.Member{}, database.Unreadable(what, errors.New("active since is missing"))
	}
	if !organizationSince.Valid || organizationSince.Time.IsZero() {
		return memberview.Member{}, database.Unreadable("organization "+tenantID.String(), errors.New("active since is missing"))
	}
	organization := tenantvo.NewTenantID(tenantID)
	admitted := admittance.New(organization, parsedStatus, organizationSince.Time, organization, personActive, personSince.Time)
	return memberview.Member{
		UserID:             userID.String(),
		TenantID:           tenantID.String(),
		Email:              parsedEmail.String(),
		DisplayName:        parsedName.String(),
		Role:               parsedRole.String(),
		Admitted:           admitted.Admits(),
		PersonActive:       personActive,
		OrganizationActive: parsedStatus.IsActive(),
		OrganizationName:   parsedOrganization.String(),
		Pending:            pending,
		ActiveSince:        admitted.Since(),
	}, nil
}
