package authenticationtest

import (
	"testing"

	"github.com/stretchr/testify/require"

	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

func (f *FakeMembers) ChangeRole(tb testing.TB, userID uservo.UserID, role uservo.Role) {
	tb.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	person, found := f.people[userID.String()]
	require.True(tb, found, "no such member")
	person.role = role
}
