package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/organization/application/listmembers"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

var _ listmembers.Finder = (*MemberFinder)(nil)

type MemberFinder struct {
	db *database.DB
}

func NewMemberFinder(db *database.DB) *MemberFinder {
	return &MemberFinder{db: db}
}

func (f *MemberFinder) Find(ctx context.Context, tenantID tenantvo.TenantID, text string, limit, offset int) ([]listmembers.Member, int, error) {
	var members []listmembers.Member
	var total int
	err := database.ReadInOneView(ctx, f.db, "the member list", func(transaction *database.Tx) error {
		var err error
		members, total, err = findMembersIn(ctx, transaction, tenantID, text, limit, offset)
		return err
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list the members: %w", err)
	}
	return members, total, nil
}

func findMembersIn(ctx context.Context, transaction *database.Tx, tenantID tenantvo.TenantID, text string, limit, offset int) (members []listmembers.Member, total int, err error) {
	pattern := "%" + database.EscapeLike(strings.ToLower(text)) + "%"
	const matching = `tenant_id = ? AND (LOWER(email) LIKE ? ESCAPE '\' OR LOWER(display_name) LIKE ? ESCAPE '\')`
	if err := transaction.QueryRowContext(ctx, `SELECT COUNT(*) FROM iam_users WHERE `+matching, tenantID.UUID(), pattern, pattern).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count the members: %w", err)
	}
	rows, err := transaction.QueryContext(ctx, `
		SELECT id, email, display_name, role, is_active, pending, created_at
		FROM iam_users
		WHERE `+matching+`
		ORDER BY email, id
		LIMIT ? OFFSET ?
	`, tenantID.UUID(), pattern, pattern, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list the members: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			members, total, err = nil, 0, fmt.Errorf("close the members: %w", closeErr)
		}
	}()

	members = []listmembers.Member{}
	for rows.Next() {
		var member listmembers.Member
		if err := rows.Scan(&member.UserID, &member.Email, &member.DisplayName, &member.Role, &member.IsActive, &member.Pending, &member.CreatedAt); err != nil {
			return nil, 0, fmt.Errorf("scan a member: %w", err)
		}
		members = append(members, member)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("read the members: %w", err)
	}
	return members, total, nil
}
