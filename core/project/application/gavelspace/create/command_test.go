package create_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/project/application/gavelspace/create"
)

func TestNewCommand(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{name: "valid", input: "monorepo"},
		{name: "line break rejected", input: "mono\nrepo", wantErr: true},
		{name: "two dots rejected", input: "..", wantErr: true},
		{name: "three thousand characters rejected", input: strings.Repeat("x", 3000), wantErr: true},
		{name: "empty name rejected", input: "", wantErr: true},
		{name: "blank name rejected", input: "   ", wantErr: true},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			cmd, err := create.NewCommand(testTenant, testCase.input)

			if testCase.wantErr {
				require.Error(t, err)
				assert.ErrorIs(t, err, create.ErrInvalidCommand)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testCase.input, cmd.Name().String())
		})
	}
}

func TestNewCommandRejectsEmptyTenant(t *testing.T) {
	_, err := create.NewCommand("", "monorepo")
	require.Error(t, err)
	assert.ErrorIs(t, err, create.ErrInvalidCommand)
}

func TestNewCommandNamesTheTenantWhenItIsNotAnId(t *testing.T) {
	_, err := create.NewCommand("not-a-uuid", "monorepo")

	require.ErrorIs(t, err, create.ErrInvalidCommand)
	assert.Equal(t, failure.Validation, failure.Of(err))
	assert.ErrorContains(t, err, "tenant id")
}
