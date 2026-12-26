package valueobjects_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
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
			gid, err := valueobjects.NewGavelspaceID(tcase.value)
			if tcase.wantErr {
				require.Error(t, err)
				assert.ErrorIs(t, err, valueobjects.ErrInvalidGavelspace)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tcase.want, gid.String())
		})
	}
}

func TestGavelspaceNameEqualAndZero(t *testing.T) {
	a, _ := valueobjects.NewGavelspaceID("ns")
	b, _ := valueobjects.NewGavelspaceID("ns")
	c, _ := valueobjects.NewGavelspaceID("other")
	assert.True(t, a.Equal(b))
	assert.False(t, a.Equal(c))
	assert.False(t, a.IsZero())
	assert.True(t, valueobjects.GavelspaceID{}.IsZero())
}
