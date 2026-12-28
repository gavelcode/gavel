package main

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/listmytokens"
	"github.com/usegavel/gavel/core/authentication/application/revokealltokens"
	"github.com/usegavel/gavel/core/authentication/application/setpassword"
	"github.com/usegavel/gavel/core/authentication/application/tokenstanding"
)

func TestReportingTheTokensSaysHowManyWereRevoked(t *testing.T) {
	var out bytes.Buffer

	err := reportTokens(&out, setpassword.Result{Revoked: 3, StandingKnown: true}, true)

	require.NoError(t, err)
	assert.Contains(t, out.String(), "revoked 3 tokens")
}

func TestReportingTheTokensSaysWhichOnesWereNotRevokedWithoutLettingTheirNameMoveTheCursor(t *testing.T) {
	result := setpassword.Result{
		StandingKnown: true,
		Revoked:       2,
		NotRevoked:    []revokealltokens.NotRevoked{{TokenID: "x", Name: "tok\x1b1"}},
		Standing:      tokenstanding.Result{Working: []listmytokens.TokenSummary{{Name: "tok\x1b1", Prefix: "gav_A"}}},
	}
	var out bytes.Buffer

	err := reportTokens(&out, result, true)

	require.NoError(t, err)
	assert.Contains(t, out.String(), "revoked 2 of 3 tokens")
	assert.Contains(t, out.String(), `not revoked: "tok\x1b1"`)
	assert.NotContains(t, out.String(), "\x1b")
	assert.NotContains(t, out.String(), "pass --revoke-tokens")
}

func TestReportingTheTokensOfAPersonWithoutOnesSaysSo(t *testing.T) {
	var out bytes.Buffer

	err := reportTokens(&out, setpassword.Result{StandingKnown: true}, true)

	require.NoError(t, err)
	assert.Contains(t, out.String(), "no token on hold or working")
}

func TestReportingTheTokensOfAPersonWhoseTokensWereNotCountedSaysSo(t *testing.T) {
	var out bytes.Buffer

	err := reportTokens(&out, setpassword.Result{UserID: "u"}, false)

	require.NoError(t, err)
	assert.Contains(t, out.String(), "could not be counted")
	assert.NotContains(t, out.String(), "no token on hold or working")
	assert.NotContains(t, out.String(), "may still be alive")
}

func TestReportingTheTokensThatCouldNotBeCountedWhenRevokingSaysTheyMayStillBeAlive(t *testing.T) {
	var out bytes.Buffer

	err := reportTokens(&out, setpassword.Result{UserID: "u"}, true)

	require.NoError(t, err)
	assert.Contains(t, out.String(), "could not be counted")
	assert.Contains(t, out.String(), "may still be alive")
}

func TestReportingTheRefusedTokensSaysExactlyWhatTheyWaitFor(t *testing.T) {
	refused := []listmytokens.TokenSummary{{Name: "ci", Prefix: "gav_A"}}
	cases := map[string]struct {
		missing  tokenstanding.Missing
		contains string
	}{
		"person": {
			tokenstanding.Missing{PersonNotActive: true, PasswordToChange: true},
			"they will work again when the person is active and the password has been changed",
		},
		"organization": {
			tokenstanding.Missing{OrganizationNotActive: true, PasswordToChange: true},
			"they will work again when the organization is active and the password has been changed",
		},
		"both": {
			tokenstanding.Missing{PersonNotActive: true, OrganizationNotActive: true, PasswordToChange: true},
			"they will work again when the person is active, the organization is active and the password has been changed",
		},
	}
	for name, scenario := range cases {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer
			result := setpassword.Result{StandingKnown: true, Standing: tokenstanding.Result{Refused: refused, Missing: scenario.missing}}

			err := reportTokens(&out, result, false)

			require.NoError(t, err)
			assert.Contains(t, out.String(), scenario.contains)
		})
	}
}
