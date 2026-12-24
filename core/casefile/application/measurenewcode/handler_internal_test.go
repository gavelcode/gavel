package measurenewcode

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

type unusedParser struct{}

func (unusedParser) ParsePerLine([]byte) (map[string]map[int]int, error) { return nil, nil }

type unusedSourceCode struct{}

func (unusedSourceCode) LanguageOf(string) string                   { return "" }
func (unusedSourceCode) PackageOf(_, _ string) (string, bool)       { return "", false }
func (unusedSourceCode) ExecutableLines(_, _ string, _ []int) []int { return nil }

func TestNewHandlerPanicsOnNilParser(t *testing.T) {
	assert.Panics(t, func() { NewHandler(nil, unusedSourceCode{}) })
}

func TestNewHandlerPanicsOnNilSourceCode(t *testing.T) {
	assert.Panics(t, func() { NewHandler(unusedParser{}, nil) })
}
