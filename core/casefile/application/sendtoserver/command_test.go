package sendtoserver_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
)

func TestNewCommand_RejectsInvalidInput(t *testing.T) {
	pass := sendtoserver.Verdict{Outcome: "pass"}
	cases := map[string]func() (sendtoserver.Command, error){
		"empty project": func() (sendtoserver.Command, error) {
			return sendtoserver.NewCommand(" ", "abc", "main", sendtoserver.Evidence{}, pass, sendtoserver.Counters{})
		},
		"empty commit": func() (sendtoserver.Command, error) {
			return sendtoserver.NewCommand("backend", "", "main", sendtoserver.Evidence{}, pass, sendtoserver.Counters{})
		},
		"empty branch": func() (sendtoserver.Command, error) {
			return sendtoserver.NewCommand("backend", "abc", "", sendtoserver.Evidence{}, pass, sendtoserver.Counters{})
		},
		"empty outcome": func() (sendtoserver.Command, error) {
			return sendtoserver.NewCommand("backend", "abc", "main", sendtoserver.Evidence{}, sendtoserver.Verdict{}, sendtoserver.Counters{})
		},
		"pleading without number": func() (sendtoserver.Command, error) {
			return sendtoserver.NewCommand("backend", "abc", "main", sendtoserver.Evidence{}, pass, sendtoserver.Counters{}, sendtoserver.WithPleading(sendtoserver.Pleading{}))
		},
	}
	for name, build := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := build()

			require.ErrorIs(t, err, sendtoserver.ErrInvalidCommand)
		})
	}
}

func TestNewCommand_CopiesTheFindings(t *testing.T) {
	findings := []evidencedto.Finding{{FilePath: "a.go"}}
	cmd, err := sendtoserver.NewCommand("backend", "abc", "main", sendtoserver.Evidence{}, sendtoserver.Verdict{Outcome: "pass"}, sendtoserver.Counters{}, sendtoserver.WithSourceFiles("/ws", findings))
	require.NoError(t, err)

	findings[0].FilePath = "changed.go"

	assert.Equal(t, "a.go", cmd.Findings()[0].FilePath)
	assert.Equal(t, "/ws", cmd.Workspace())
}

func TestCommand_ExposesThePleadingOnlyWhenGiven(t *testing.T) {
	plain, err := sendtoserver.NewCommand("backend", "abc", "main", sendtoserver.Evidence{}, sendtoserver.Verdict{Outcome: "pass"}, sendtoserver.Counters{})
	require.NoError(t, err)
	filed, err := sendtoserver.NewCommand("backend", "abc", "main", sendtoserver.Evidence{}, sendtoserver.Verdict{Outcome: "pass"}, sendtoserver.Counters{}, sendtoserver.WithPleading(sendtoserver.Pleading{Number: 3}))
	require.NoError(t, err)

	_, has := plain.Pleading()
	pleading, hasFiled := filed.Pleading()

	assert.False(t, has)
	assert.True(t, hasFiled)
	assert.Equal(t, 3, pleading.Number)
}
