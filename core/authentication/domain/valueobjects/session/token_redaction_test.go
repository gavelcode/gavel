package session_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/redaction"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
)

var tokenText = validSessionToken[:43]

func TestTokenNeverPrintsItself(t *testing.T) {
	token, err := session.NewToken(tokenText)
	require.NoError(t, err)

	asJSON, err := json.Marshal(struct{ Token session.Token }{token})
	require.NoError(t, err)
	var logged bytes.Buffer
	slog.New(slog.NewTextHandler(&logged, nil)).Info("opened", "token", token)

	outputs := map[string]string{
		"%s":              fmt.Sprintf("%s", token),
		"%v":              fmt.Sprintf("%v", token),
		"%+v":             fmt.Sprintf("%+v", token),
		"%#v":             fmt.Sprintf("%#v", token),
		"%q":              fmt.Sprintf("%q", token),
		"%x":              fmt.Sprintf("%x", token),
		"%+v of a struct": fmt.Sprintf("%+v", struct{ T session.Token }{token}),
		"json":            string(asJSON),
		"slog":            logged.String(),
	}
	for name, out := range outputs {
		assert.NotContains(t, out, tokenText, name)
		assert.NotContains(t, out, fmt.Sprintf("%x", tokenText), name)
	}
	assert.Equal(t, redaction.Text, token.String())
}

func TestTokenRevealIsTheOnlyWayToTheText(t *testing.T) {
	token, err := session.NewToken(tokenText)
	require.NoError(t, err)
	assert.Equal(t, tokenText, token.Reveal())
}
