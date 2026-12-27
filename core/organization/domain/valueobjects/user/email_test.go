package user_test

import (
	"net/mail"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

func TestNewEmail(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		want    string
		wantErr bool
	}{
		{name: "plain valid", value: "alice@example.com", want: "alice@example.com"},
		{name: "uppercase normalised", value: "Alice@Example.COM", want: "alice@example.com"},
		{name: "surrounding whitespace trimmed", value: "  bob@example.com  ", want: "bob@example.com"},
		{name: "subaddress kept", value: "alice+test@example.com", want: "alice+test@example.com"},
		{name: "dotted local part kept", value: "first.last@example.com", want: "first.last@example.com"},
		{name: "empty rejected", value: "", wantErr: true},
		{name: "whitespace-only rejected", value: "   ", wantErr: true},
		{name: "no at sign rejected", value: "alice.example.com", wantErr: true},
		{name: "missing local part rejected", value: "@example.com", wantErr: true},
		{name: "missing domain rejected", value: "alice@", wantErr: true},
		{name: "two at signs rejected", value: "a@b@c", wantErr: true},
		{name: "domain without dot rejected", value: "alice@localhost", wantErr: true},
		{name: "internal whitespace rejected", value: "alice @example.com", wantErr: true},
		{name: "trailing comma rejected", value: "ops@corp.com,", wantErr: true},
		{name: "empty domain label rejected", value: "ops@corp..com", wantErr: true},
		{name: "display name around the address rejected", value: "Ops <ops@corp.com>", wantErr: true},
		{name: "quoted local part rejected", value: `"ops team"@corp.com`, wantErr: true},
		{name: "comment rejected", value: "ops@corp.com (team)", wantErr: true},
		{name: "list of addresses rejected", value: "ops@corp.com, dev@corp.com", wantErr: true},
		{name: "a megabyte rejected", value: strings.Repeat("a", 900000) + "@corp.com", wantErr: true},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			email, err := user.NewEmail(tcase.value)
			if tcase.wantErr {
				require.Error(t, err)
				assert.ErrorIs(t, err, user.ErrInvalidEmail)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tcase.want, email.String())
		})
	}
}

func TestEmailEqualAndZero(t *testing.T) {
	original, err := user.NewEmail("alice@example.com")
	require.NoError(t, err)
	sameNormalised, err := user.NewEmail("ALICE@example.com")
	require.NoError(t, err)
	different, err := user.NewEmail("bob@example.com")
	require.NoError(t, err)

	assert.True(t, original.Equal(sameNormalised), "case-different inputs must normalise to equal Emails")
	assert.False(t, original.Equal(different))
}

func TestAnEmailIsTheAddressThatTheContractReadsBack(t *testing.T) {
	for _, raw := range []string{"alice@example.com", "Alice@Example.COM", "alice+test@example.com", "first.last@sub.example.co.uk", "a_b-c@example.org"} {
		email, err := user.NewEmail(raw)
		require.NoError(t, err, raw)
		parsed, err := mail.ParseAddress(email.String())
		require.NoError(t, err, raw)
		assert.Equal(t, email.String(), parsed.Address, "%s is not the address that net/mail reads from it", raw)
	}
}

func TestReconstituteEmailReadsWhatWasStoredBeforeTheRuleWasTheContractsOne(t *testing.T) {
	for _, stored := range []string{"ops@corp.com,", "ops@corp..com", "Ops@Corp.com,", "x"} {
		email, err := user.ReconstituteEmail(stored)

		require.NoError(t, err, stored)
		assert.Equal(t, strings.ToLower(stored), email.String())
	}
	_, err := user.ReconstituteEmail("   ")
	require.ErrorIs(t, err, user.ErrInvalidEmail)
}
