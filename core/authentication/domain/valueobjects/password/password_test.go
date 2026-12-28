package password_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	"github.com/usegavel/gavel/core/platform/domain/failure"
)

func TestNewPasswordAcceptsAtLeastEightCharacters(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		ok   bool
	}{
		{name: "eight ascii characters", raw: "abcdefgh", ok: true},
		{name: "seven ascii characters", raw: "abcdefg", ok: false},
		{name: "eight characters of two bytes each", raw: "ññññññññ", ok: true},
		{name: "seven characters of two bytes each", raw: "ñññññññ", ok: false},
		{name: "empty", raw: "", ok: false},
		{name: "only spaces", raw: "        ", ok: false},
		{name: "only whitespace of other kinds", raw: "\t\t\n\n\t\t\n\n", ok: false},
		{name: "spaces around real characters", raw: "  abcdef  ", ok: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := password.NewPassword(tc.raw)
			if tc.ok {
				require.NoError(t, err)
				assert.Equal(t, tc.raw, got.Reveal())
				return
			}
			require.ErrorIs(t, err, password.ErrInvalid)
			assert.Equal(t, failure.Validation, failure.Of(err))
		})
	}
}

func TestPasswordNeverPrintsItself(t *testing.T) {
	const secret = "correct horse battery staple"
	chosen, err := password.NewPassword(secret)
	require.NoError(t, err)

	asJSON, err := json.Marshal(struct{ Password password.Password }{chosen})
	require.NoError(t, err)
	var logged bytes.Buffer
	slog.New(slog.NewTextHandler(&logged, nil)).Info("attempt", "password", chosen)
	var loggedJSON bytes.Buffer
	slog.New(slog.NewJSONHandler(&loggedJSON, nil)).Info("attempt", "password", chosen)

	outputs := map[string]string{
		"%s":              fmt.Sprintf("%s", chosen),
		"%v":              fmt.Sprintf("%v", chosen),
		"%+v":             fmt.Sprintf("%+v", chosen),
		"%#v":             fmt.Sprintf("%#v", chosen),
		"%q":              fmt.Sprintf("%q", chosen),
		"%x":              fmt.Sprintf("%x", chosen),
		"%v of a struct":  fmt.Sprintf("%v", struct{ P password.Password }{chosen}),
		"%+v of a struct": fmt.Sprintf("%+v", struct{ P password.Password }{chosen}),
		"%#v of a struct": fmt.Sprintf("%#v", struct{ P password.Password }{chosen}),
		"%v of a pointer": fmt.Sprintf("%v", &chosen),
		"json":            string(asJSON),
		"slog text":       logged.String(),
		"slog json":       loggedJSON.String(),
	}
	for name, out := range outputs {
		assert.NotContains(t, out, secret, name)
		assert.NotContains(t, out, hexOf(secret), name)
	}
	assert.Equal(t, password.Redacted, chosen.String())
	assert.Equal(t, password.Redacted, chosen.GoString())
	assert.True(t, strings.Contains(string(asJSON), password.Redacted))
}

func TestPasswordRevealIsTheOnlyWayToTheText(t *testing.T) {
	chosen, err := password.NewPassword("correct horse battery staple")
	require.NoError(t, err)
	assert.Equal(t, "correct horse battery staple", chosen.Reveal())
}

func hexOf(s string) string { return fmt.Sprintf("%x", s) }
