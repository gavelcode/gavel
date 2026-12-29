package reportchecks_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/reportchecks"
)

func TestNewCommand_AnOptionGivenEmptyIsRefusedAndNamed(t *testing.T) {
	cases := map[string]struct {
		option reportchecks.CommandOption
		name   string
	}{
		"project": {reportchecks.WithProject("  "), "project"},
		"commit":  {reportchecks.WithCommit(""), "commit"},
	}
	for name, each := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := reportchecks.NewCommand("/workspace", each.option)

			var empty reportchecks.EmptyOptionError
			require.ErrorAs(t, err, &empty)
			assert.Equal(t, each.name, empty.Option)
			assert.ErrorIs(t, err, reportchecks.ErrInvalidCommand)
		})
	}
}

func TestNewCommand_AnOptionThatIsGivenIsKept(t *testing.T) {
	command, err := reportchecks.NewCommand("/workspace", reportchecks.WithProject("core"), reportchecks.WithCommit("abc"))

	require.NoError(t, err)
	assert.Equal(t, "core", command.Project())
	assert.Equal(t, "abc", command.Commit())
}

func TestAReportSaysWhetherItsCheckHasTheDefaultName(t *testing.T) {
	assert.True(t, reportchecks.Report{}.HasDefaultName())
	assert.True(t, reportchecks.Report{Name: reportchecks.DefaultCheckName}.HasDefaultName())
	assert.False(t, reportchecks.Report{Name: "gavel-web"}.HasDefaultName())
}

func TestTheCheckOfACommandWithoutNameHasTheDefaultName(t *testing.T) {
	command, err := reportchecks.NewCommand("/workspace")
	require.NoError(t, err)

	assert.Equal(t, reportchecks.DefaultCheckName, command.CheckName())
}
