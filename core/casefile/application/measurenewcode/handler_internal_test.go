package measurenewcode

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNewHandlerPanicsOnNilSourceCode(t *testing.T) {
	assert.Panics(t, func() { NewHandler(nil) })
}
