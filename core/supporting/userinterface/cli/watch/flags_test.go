package watch_test

import (
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/supporting/userinterface/cli/watch"
)

func TestRegisterFlagsBindsAllFlags(t *testing.T) {
	cmd := &cobra.Command{}
	opts := &watch.Options{}

	watch.RegisterFlags(cmd, opts)

	assert.NotNil(t, cmd.Flags().Lookup("debounce"))
	assert.NotNil(t, cmd.Flags().Lookup("languages"))
	assert.NotNil(t, cmd.Flags().Lookup("workspace"))
}
