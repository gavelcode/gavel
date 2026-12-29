package gavelspace_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	gavelspacevo "github.com/usegavel/gavel/core/project/domain/valueobjects/gavelspace"
)

func TestNewGavelspaceName(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		want    string
		wantErr bool
	}{
		{name: "valid name", value: "monorepo", want: "monorepo"},
		{name: "with hyphens and dots", value: "acme.payments-team", want: "acme.payments-team"},
		{name: "with spaces and accents inside", value: "Ñandú team", want: "Ñandú team"},
		{name: "surrounding whitespace trimmed", value: "  monorepo \t", want: "monorepo"},
		{name: "hundred characters kept", value: strings.Repeat("é", 100), want: strings.Repeat("é", 100)},
		{name: "empty rejected", value: "", wantErr: true},
		{name: "whitespace rejected", value: "   ", wantErr: true},
		{name: "line break rejected", value: "mono\nrepo", wantErr: true},
		{name: "escape sequence rejected", value: "mono\x1b[2Jrepo", wantErr: true},
		{name: "C1 control rejected", value: "mono\u009brepo", wantErr: true},
		{name: "invalid UTF-8 rejected", value: "mono\xffrepo", wantErr: true},
		{name: "more than a hundred characters rejected", value: strings.Repeat("é", 101), wantErr: true},
		{name: "single dot rejected", value: ".", wantErr: true},
		{name: "double dot rejected", value: "..", wantErr: true},
		{name: "double dot with whitespace rejected", value: " .. ", wantErr: true},
		{name: "dot inside kept", value: "a..b", want: "a..b"},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			gid, err := gavelspacevo.NewGavelspaceID(tcase.value)
			if tcase.wantErr {
				require.Error(t, err)
				assert.ErrorIs(t, err, gavelspacevo.ErrInvalidGavelspace)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tcase.want, gid.String())
		})
	}
}

func TestGavelspaceNameEqualAndZero(t *testing.T) {
	first, err := gavelspacevo.NewGavelspaceID("ns")
	require.NoError(t, err)
	second, err := gavelspacevo.NewGavelspaceID("ns")
	require.NoError(t, err)
	other, err := gavelspacevo.NewGavelspaceID("other")
	require.NoError(t, err)
	assert.True(t, first.Equal(second))
	assert.False(t, first.Equal(other))
	assert.False(t, first.IsZero())
	assert.True(t, gavelspacevo.GavelspaceID{}.IsZero())
}
