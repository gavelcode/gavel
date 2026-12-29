package measurenewcode

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

type unusedSourceCode struct{}

func (unusedSourceCode) PackageOf(_, _ string) (string, bool)       { return "", false }
func (unusedSourceCode) ExecutableLines(_, _ string, _ []int) []int { return nil }

func TestNewHandlerPanicsOnNilSourceCode(t *testing.T) {
	assert.Panics(t, func() { NewHandler(nil) })
}
