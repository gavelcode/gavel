package yamldocument_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/usegavel/gavel/core/platform/infrastructure/yamldocument"
)

func afterTheFirst(t *testing.T, text string) *yaml.Decoder {
	t.Helper()
	decoder := yaml.NewDecoder(strings.NewReader(text))
	var first map[string]any
	require.NoError(t, decoder.Decode(&first))
	return decoder
}

func TestOneDocumentIsFine(t *testing.T) {
	for name, text := range map[string]string{
		"alone":              "a: 1\n",
		"with a mark before": "---\na: 1\n",
		"with a mark after":  "a: 1\n---\n",
		"with comments only": "a: 1\n---\n# nothing here\n",
		"with an end mark":   "a: 1\n...\n",
	} {
		t.Run(name, func(t *testing.T) {
			assert.NoError(t, yamldocument.RefuseMore(afterTheFirst(t, text)))
		})
	}
}

func TestASecondDocumentWithContentIsRefused(t *testing.T) {
	for name, text := range map[string]string{
		"right after":           "a: 1\n---\nb: 2\n",
		"after an empty one":    "a: 1\n---\n---\nb: 2\n",
		"that cannot be parsed": "a: 1\n---\nb: [\n",
	} {
		t.Run(name, func(t *testing.T) {
			assert.Error(t, yamldocument.RefuseMore(afterTheFirst(t, text)))
		})
	}
}
