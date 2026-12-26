package tenant_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

func TestNewDisplayName(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "plain", input: "Acme Corp", want: "Acme Corp"},
		{name: "surrounding whitespace trimmed", input: "  Acme Corp \t", want: "Acme Corp"},
		{name: "empty rejected", input: "", wantErr: true},
		{name: "whitespace rejected", input: " \t ", wantErr: true},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			got, err := tenant.NewDisplayName(tcase.input)

			if tcase.wantErr {
				require.Error(t, err)
				require.ErrorIs(t, err, tenant.ErrInvalidTenant)
				assert.True(t, got.IsZero())
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tcase.want, got.String())
			assert.False(t, got.IsZero())
		})
	}
}

func TestDisplayNameEqual(t *testing.T) {
	first, err := tenant.NewDisplayName("a")
	require.NoError(t, err)
	same, err := tenant.NewDisplayName(" a ")
	require.NoError(t, err)
	other, err := tenant.NewDisplayName("b")
	require.NoError(t, err)

	assert.True(t, first.Equal(same))
	assert.False(t, first.Equal(other))
	assert.True(t, tenant.DisplayName{}.IsZero())
}
