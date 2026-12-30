package tokentext_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/platform/domain/tokentext"
)

const realShape = "gav_Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3x"

func TestAGavelTokenStartsWithGav(t *testing.T) {
	assert.Equal(t, "gav_", tokentext.Prefix)
}

func TestHasSaysWhetherATokenIsWritten(t *testing.T) {
	assert.True(t, tokentext.Text(realShape).Has())
	assert.True(t, tokentext.Text("key: "+realShape+" # note").Has())
	assert.True(t, tokentext.Text("Bearer"+realShape).Has())
	assert.True(t, tokentext.Text("gav_"+"abcdefghij0123456789").Has())
}

func TestHasIsFalseForWhatOnlyLooksLikeTheBeginningOfAToken(t *testing.T) {
	for _, text := range []string{
		"", "gav_", "gav_api", "my_gav_shop", "gav_abcdefghij012345678", "Gav_abcdefghij0123456789abc",
		"gavel", "the gavel is not a gav_ token", "https://gavel.example.com/gav_api/v1",
	} {
		assert.False(t, tokentext.Text(text).Has(), text)
	}
}

func TestHideReplacesWhatLooksLikeATokenAndNothingElse(t *testing.T) {
	tests := map[string]string{
		`the key "` + realShape + `" is odd`:  `the key "` + tokentext.Hidden + `" is odd`,
		realShape + "," + realShape:           tokentext.Hidden + "," + tokentext.Hidden,
		"*" + realShape:                       "*" + tokentext.Hidden,
		"a gav_api and my_gav_shop stay":      "a gav_api and my_gav_shop stay",
		"nothing to hide":                     "nothing to hide",
		"Bearer" + realShape + " and gav_api": "Bearer" + tokentext.Hidden + " and gav_api",
	}
	for text, want := range tests {
		assert.Equal(t, want, tokentext.Text(text).Hide(), text)
	}
}
