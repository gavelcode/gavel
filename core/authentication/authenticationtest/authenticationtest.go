package authenticationtest

import (
	"testing"

	"github.com/stretchr/testify/require"

	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	sessionvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
)

func APITokenName(tb testing.TB, value string) apitokenvo.Name {
	tb.Helper()
	name, err := apitokenvo.NewName(value)
	require.NoError(tb, err)
	return name
}

func UserAgent(value string) sessionvo.UserAgent {
	return sessionvo.NewUserAgent(value)
}

func IPAddress(value string) sessionvo.IPAddress {
	return sessionvo.NewIPAddress(value)
}
