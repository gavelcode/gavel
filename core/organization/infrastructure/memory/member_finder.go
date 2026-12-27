package memory

import (
	"context"
	"sort"
	"strings"

	"github.com/usegavel/gavel/core/organization/application/listmembers"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

var _ listmembers.Finder = (*MemberFinder)(nil)

type MemberFinder struct {
	users *UserRepository
}

func NewMemberFinder(users *UserRepository) *MemberFinder {
	return &MemberFinder{users: users}
}

func (f *MemberFinder) Find(_ context.Context, tenantID tenantvo.TenantID, text string, limit, offset int) ([]listmembers.Member, int, error) {
	needle := strings.ToLower(text)
	f.users.mu.RLock()
	found := make([]listmembers.Member, 0, len(f.users.byID))
	for _, member := range f.users.byID {
		if !member.TenantID().Equal(tenantID) {
			continue
		}
		if needle != "" && !strings.Contains(strings.ToLower(member.Email().String()), needle) && !strings.Contains(strings.ToLower(member.DisplayName()), needle) {
			continue
		}
		found = append(found, listmembers.Member{
			UserID:      member.ID().String(),
			Email:       member.Email().String(),
			DisplayName: member.DisplayName(),
			Role:        member.Role().String(),
			IsActive:    member.IsActive(),
			Pending:     member.IsPending(),
			CreatedAt:   member.CreatedAt(),
		})
	}
	f.users.mu.RUnlock()

	sort.Slice(found, func(i, j int) bool {
		if found[i].Email != found[j].Email {
			return found[i].Email < found[j].Email
		}
		return found[i].UserID < found[j].UserID
	})
	total := len(found)
	start := min(offset, total)
	end := min(start+limit, total)
	return found[start:end], total, nil
}
