package valueobjects_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/pleading/domain/valueobjects"
)

func TestNewPleadingStatus(t *testing.T) {
	tests := []struct {
		name      string
		value     string
		want      valueobjects.Status
		expectErr bool
	}{
		{name: "open", value: "open", want: valueobjects.StatusOpen, expectErr: false},
		{name: "merged", value: "merged", want: valueobjects.StatusMerged, expectErr: false},
		{name: "closed", value: "closed", want: valueobjects.StatusClosed, expectErr: false},
		{name: "empty rejected", value: "", expectErr: true},
		{name: "unknown rejected", value: "approved", expectErr: true},
		{name: "uppercase rejected", value: "OPEN", expectErr: true},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			got, err := valueobjects.NewStatus(tcase.value)
			if tcase.expectErr {
				require.Error(t, err)
				assert.ErrorIs(t, err, valueobjects.ErrInvalidStatus)
				return
			}
			require.NoError(t, err)
			assert.True(t, tcase.want.Equal(got))
			assert.Equal(t, tcase.value, got.String())
		})
	}
}
