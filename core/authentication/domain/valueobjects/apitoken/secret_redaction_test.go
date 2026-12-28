package apitoken_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/redaction"
)

func TestSecretNeverPrintsItself(t *testing.T) {
	secret, err := apitoken.NewSecret(validSecret)
	require.NoError(t, err)

	asJSON, err := json.Marshal(struct{ Secret apitoken.Secret }{secret})
	require.NoError(t, err)
	var logged bytes.Buffer
	slog.New(slog.NewTextHandler(&logged, nil)).Info("issued", "secret", secret)

	outputs := map[string]string{
		"%s":              fmt.Sprintf("%s", secret),
		"%v":              fmt.Sprintf("%v", secret),
		"%+v":             fmt.Sprintf("%+v", secret),
		"%#v":             fmt.Sprintf("%#v", secret),
		"%q":              fmt.Sprintf("%q", secret),
		"%x":              fmt.Sprintf("%x", secret),
		"%+v of a struct": fmt.Sprintf("%+v", struct{ S apitoken.Secret }{secret}),
		"json":            string(asJSON),
		"slog":            logged.String(),
	}
	for name, out := range outputs {
		assert.NotContains(t, out, validSecret, name)
		assert.NotContains(t, out, fmt.Sprintf("%x", validSecret), name)
	}
	assert.Equal(t, redaction.Text, secret.String())
}

func TestSecretRevealIsTheOnlyWayToTheText(t *testing.T) {
	secret, err := apitoken.NewSecret(validSecret)
	require.NoError(t, err)
	assert.Equal(t, validSecret, secret.Reveal())
	assert.Equal(t, validSecret[:12], secret.Prefix())
}
