package iamtest

import (
	"testing"

	"github.com/stretchr/testify/require"

	apitokenvo "github.com/usegavel/gavel/core/iam/domain/valueobjects/apitoken"
	sessionvo "github.com/usegavel/gavel/core/iam/domain/valueobjects/session"
	tenantvo "github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/iam/domain/valueobjects/user"
)

func APITokenName(tb testing.TB, value string) apitokenvo.Name {
	tb.Helper()
	name, err := apitokenvo.NewName(value)
	require.NoError(tb, err)
	return name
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

func PasswordChange(required bool) uservo.PasswordChange {
	return uservo.NewPasswordChange(required)
}

func UserAgent(value string) sessionvo.UserAgent {
	return sessionvo.NewUserAgent(value)
}

func IPAddress(value string) sessionvo.IPAddress {
	return sessionvo.NewIPAddress(value)
}
