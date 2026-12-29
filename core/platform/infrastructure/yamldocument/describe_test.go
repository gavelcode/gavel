package yamldocument_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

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
