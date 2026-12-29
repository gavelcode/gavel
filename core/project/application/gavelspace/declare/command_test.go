package declare_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/application/gavelspace/declare"
)

const testTenant = "22222222-2222-2222-2222-222222222222"

func TestNewCommandKeepsTheKeysOnceAndInOrder(t *testing.T) {
	cmd, err := declare.NewCommand(testTenant, " mono ", []string{"core", "cli", "core"})

	require.NoError(t, err)
	assert.Equal(t, "mono", cmd.Name().String())
	require.Len(t, cmd.ProjectKeys(), 2)
	assert.Equal(t, "core", cmd.ProjectKeys()[0].String())
	assert.Equal(t, "cli", cmd.ProjectKeys()[1].String())
}

func TestNewCommandRefusesWhatCannotBeDeclared(t *testing.T) {
	tooMany := make([]string, declare.MaxProjects+1)
	for index := range tooMany {
		tooMany[index] = fmt.Sprintf("p%d", index)
	}
	tests := []struct {
		name   string
		tenant string
		gavel  string
		keys   []string
		words  string
	}{
		{name: "empty tenant", tenant: "", gavel: "mono", keys: []string{"core"}, words: "tenantID"},
		{name: "tenant that is not an id", tenant: "x", gavel: "mono", keys: []string{"core"}, words: "tenant id"},
		{name: "name with a line break", tenant: testTenant, gavel: "a\nb", keys: []string{"core"}, words: "gavelspace name"},
		{name: "name of two dots", tenant: testTenant, gavel: "..", keys: []string{"core"}, words: "gavelspace name"},
		{name: "no keys", tenant: testTenant, gavel: "mono", keys: nil, words: "at least one"},
		{name: "key that is not a key", tenant: testTenant, gavel: "mono", keys: []string{"Core Module"}, words: "project key"},
		{name: "too many keys", tenant: testTenant, gavel: "mono", keys: tooMany, words: "at most"},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			_, err := declare.NewCommand(tcase.tenant, tcase.gavel, tcase.keys)

			require.ErrorIs(t, err, declare.ErrInvalidCommand)
			assert.ErrorContains(t, err, tcase.words)
		})
	}
}
