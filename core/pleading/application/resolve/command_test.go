package resolve_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/pleading/application/resolve"
)

func TestNewCommand(t *testing.T) {
	tests := []struct {
		name       string
		pleadingID string
		outcome    string
		expectErr  bool
	}{
		{name: "merged valid", pleadingID: "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbb1", outcome: "merged", expectErr: false},
		{name: "closed valid", pleadingID: "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbb1", outcome: "closed", expectErr: false},
		{name: "open rejected", pleadingID: "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbb1", outcome: "open", expectErr: true},
		{name: "unknown outcome rejected", pleadingID: "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbb1", outcome: "approved", expectErr: true},
		{name: "empty outcome rejected", pleadingID: "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbb1", outcome: "", expectErr: true},
		{name: "empty pleadingID rejected", pleadingID: "", outcome: "merged", expectErr: true},
		{name: "whitespace pleadingID rejected", pleadingID: "   ", outcome: "merged", expectErr: true},
		{name: "uppercase outcome rejected", pleadingID: "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbb1", outcome: "MERGED", expectErr: true},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			cmd, err := resolve.NewCommand("22222222-2222-2222-2222-222222222222", testCase.pleadingID, testCase.outcome)
			if testCase.expectErr {
				require.Error(t, err)
				assert.ErrorIs(t, err, resolve.ErrInvalidCommand)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testCase.pleadingID, cmd.PleadingID().String())
			assert.Equal(t, testCase.outcome, cmd.Outcome())
		})
	}
}
