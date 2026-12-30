package yamldocument_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/infrastructure/yamldocument"
)

const written = "gav_Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3x"

func TestRefuseTokens_ATokenAnywhereStopsTheReadingAndNamesTheLineNotTheToken(t *testing.T) {
	for name, text := range map[string]string{
		"a value":          "name: " + written + "\n",
		"a key":            "name: x\n" + written + ": y\n",
		"a nested value":   "a:\n  b:\n    - c: " + written + "\n",
		"a flow list":      "a: [x, " + written + "]\n",
		"a quoted value":   "a: \"" + written + "\"\n",
		"an alias":         "a: *" + written + "\n",
		"a comment":        "a: b\n# " + written + "\n",
		"inside a text":    "a: https://" + written + "@host\n",
		"another server":   "server:\n  url: " + written + "\n  token: x\n",
		"a block scalar":   "a: |\n  one\n  " + written + "\n",
		"a second token":   "server:\n  token: " + written + "\n  url: " + written + "\n",
		"in the beginning": written + "\n",
		"an escaped key":   "name: x\n\"\\u0067av_" + written[4:] + "\": y\n",
		"an escaped value": "name: \"\\x67av_" + written[4:] + "\"\n",
	} {
		err := yamldocument.RefuseTokens([]byte(text), "server.token")

		require.Error(t, err, name)
		assert.NotContains(t, err.Error(), "Ab3Ab3", name)
		assert.Contains(t, err.Error(), "server.token", name)
		assert.Contains(t, err.Error(), "GAVEL_TOKEN", name)
		assert.Contains(t, err.Error(), "revoked", name)
		assert.Regexp(t, `^line \d+: `, err.Error(), name)
	}
}

func TestRefuseTokens_SaysTheLineOfTheToken(t *testing.T) {
	err := yamldocument.RefuseTokens([]byte("a: 1\nb: 2\nc: "+written+"\n"), "server.token")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "line 3:")
}

func TestRefuseTokens_TheTokenOfTheServerIsTheOneThatMayBeWritten(t *testing.T) {
	text := "name: x\nserver:\n  url: https://host.example\n  token: " + written + "\nprojects: []\n"

	require.NoError(t, yamldocument.RefuseTokens([]byte(text), "server.token"))
	require.Error(t, yamldocument.RefuseTokens([]byte(text)))
}

func TestRefuseTokens_WhatOnlyLooksLikeTheBeginningOfATokenIsNotOne(t *testing.T) {
	text := "name: gav_api\nprojects:\n  - name: my_gav_shop\n    pattern: //gav_shop/...\n  - name: gav_short_name\n"

	require.NoError(t, yamldocument.RefuseTokens([]byte(text), "server.token"))
}

func TestRefuseTokens_AFileThatIsNotYAMLIsLeftToTheReaderToRefuse(t *testing.T) {
	require.NoError(t, yamldocument.RefuseTokens([]byte("a: [x\n"), "server.token"))
	require.NoError(t, yamldocument.RefuseTokens(nil))
}
