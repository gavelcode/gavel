package organizationtest

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/repositories"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

func TenantSlug(tb testing.TB, value string) tenantvo.Slug {
	tb.Helper()
	slug, err := tenantvo.NewSlug(value)
	require.NoError(tb, err)
	return slug
}

func UserEmail(tb testing.TB, value string) uservo.Email {
	tb.Helper()
	email, err := uservo.NewEmail(value)
	require.NoError(tb, err)
	return email
}

func TenantDisplayName(tb testing.TB, value string) tenantvo.DisplayName {
	tb.Helper()
	name, err := tenantvo.NewDisplayName(value)
	require.NoError(tb, err)
	return name
}

func UserDisplayName(tb testing.TB, value string) uservo.DisplayName {
	tb.Helper()
	name, err := uservo.NewDisplayName(value)
	require.NoError(tb, err)
	return name
}

func OtherAdministrators(tb testing.TB, count int) uservo.OtherAdministrators {
	tb.Helper()
	others, err := uservo.NewOtherAdministrators(count)
	require.NoError(tb, err)
	return others
}

func Admit(tb testing.TB, users repositories.UserRepository, userID string, admittedAt time.Time) {
	tb.Helper()
	id, err := uservo.ParseUserID(userID)
	require.NoError(tb, err)
	member, err := users.ByID(tb.Context(), id)
	require.NoError(tb, err)
	require.NoError(tb, member.Admit(admittedAt))
	member.ClearEvents()
	require.NoError(tb, users.Save(tb.Context(), member))
}
