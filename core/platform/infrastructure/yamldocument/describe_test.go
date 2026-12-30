package yamldocument_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/usegavel/gavel/core/platform/domain/tokentext"
	"github.com/usegavel/gavel/core/platform/infrastructure/yamldocument"
)

type rule struct {
	Name   string   `yaml:"name"`
	Limit  int      `yaml:"limit"`
	Forbid []string `yaml:"forbid,omitempty"`
}

type document struct {
	Name  string `yaml:"name"`
	Rules []rule `yaml:"rules"`
	Skip  string `yaml:"-"`
}

func decode(t *testing.T, text string) error {
	t.Helper()
	decoder := yaml.NewDecoder(strings.NewReader(text))
	decoder.KnownFields(true)
	var into document
	if err := decoder.Decode(&into); err != nil {
		return fmt.Errorf("decode the document: %w", err)
	}
	return nil
}

func TestDescribe_AnEmptyFileIsAnEmptyFile(t *testing.T) {
	err := decode(t, "")

	require.Error(t, err)
	assert.Equal(t, "the file is empty", yamldocument.Describe(err).Error())
}

func TestDescribe_AKeyTheFileDoesNotKnowSaysTheLineAndTheKeyAsWritten(t *testing.T) {
	err := decode(t, "nme: x\n")

	described := yamldocument.Describe(err).Error()

	assert.Equal(t, `line 1: the key "nme" is not one this file knows`, described)
	assert.NotContains(t, described, "document")
	assert.NotContains(t, described, "unmarshal")
}

func TestDescribe_AKeyOfANestedPartSaysItsLine(t *testing.T) {
	err := decode(t, "name: x\nrules:\n  - name: a\n    limt: 3\n")

	described := yamldocument.Describe(err).Error()

	assert.Equal(t, `line 4: the key "limt" is not one this file knows`, described)
}

func TestDescribe_EveryUnknownKeyIsSaid(t *testing.T) {
	err := decode(t, "nme: x\nrulez: []\n")

	described := yamldocument.Describe(err).Error()

	assert.Contains(t, described, `"nme"`)
	assert.Contains(t, described, `"rulez"`)
}

func TestDescribe_AValueOfAnotherKindSaysWhatWasExpectedWithoutGoTypes(t *testing.T) {
	err := decode(t, "name: x\nrules:\n  - name: a\n    limit: many\n")

	described := yamldocument.Describe(err).Error()

	assert.Equal(t, `line 4: "many" cannot be read as a number`, described)
}

func TestDescribe_ASyntaxErrorLosesTheLibraryPrefix(t *testing.T) {
	err := decode(t, "name: [x\n")

	require.Error(t, err)
	assert.False(t, strings.HasPrefix(yamldocument.Describe(err).Error(), "yaml:"))
}

func TestDescribe_AListWhereAMappingGoesAndAMappingWhereAListGoesSaySoWithoutGoTypes(t *testing.T) {
	type holder struct {
		Tooling map[string][]string `yaml:"tooling"`
		Rules   []string            `yaml:"rules"`
	}
	decodeInto := func(text string) error {
		decoder := yaml.NewDecoder(strings.NewReader(text))
		decoder.KnownFields(true)
		var into holder
		return decoder.Decode(&into)
	}

	assert.Equal(t, "line 1: a list cannot be read as a mapping", yamldocument.Describe(decodeInto("tooling: [go, java]\n")).Error())
	assert.Equal(t, "line 1: a mapping cannot be read as a list", yamldocument.Describe(decodeInto("rules: {a: b}\n")).Error())
	assert.Equal(t, `line 1: "go" cannot be read as a mapping`, yamldocument.Describe(decodeInto("tooling: go\n")).Error())
}

func TestDescribe_AnAliasThatNothingDefinesIsNamedWithTheAdviceAboutQuotes(t *testing.T) {
	for _, name := range []string{"nobody", "gav_api", "gav_short_name"} {
		for _, text := range []string{"name: *" + name + "\n", "*" + name + ": x\n", "rules:\n  - name: *" + name + "\n"} {
			described := yamldocument.Describe(decode(t, text)).Error()

			assert.Equal(t, "the alias *"+name+" is not defined anywhere: a value that starts with * is an alias and must go between quotes", described, text)
		}
	}
}

func TestDescribe_AnAliasThatLooksLikeATokenIsNamedWithoutTheToken(t *testing.T) {
	described := yamldocument.Describe(decode(t, "name: *gav_Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3x\n")).Error()

	assert.NotContains(t, described, "Ab3Ab3")
	assert.Contains(t, described, "the alias *"+tokentext.Hidden)
}

func TestDescribe_AnAliasThatIsDefinedStillWorks(t *testing.T) {
	assert.NoError(t, decode(t, "name: x\nrules:\n  - &one {name: a, limit: 1}\n  - *one\n"))
}
