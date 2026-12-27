package wire_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/wire"
)

type body struct {
	Min wire.Required[float64] `json:"min"`
	Max wire.Required[int32]   `json:"max"`
}

func TestARequiredValueKnowsWhetherItWasSent(t *testing.T) {
	tests := []struct {
		name        string
		json        string
		wantMin     float64
		wantMinSent bool
		wantMaxSent bool
	}{
		{name: "absent", json: `{}`},
		{name: "null", json: `{"min":null,"max":null}`},
		{name: "zero", json: `{"min":0,"max":0}`, wantMinSent: true, wantMaxSent: true},
		{name: "a number", json: `{"min":82.5,"max":3}`, wantMin: 82.5, wantMinSent: true, wantMaxSent: true},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			var decoded body

			require.NoError(t, json.Unmarshal([]byte(testCase.json), &decoded))

			value, sent := decoded.Min.Get()
			assert.Equal(t, testCase.wantMinSent, sent)
			assert.InDelta(t, testCase.wantMin, value, 0)
			_, sent = decoded.Max.Get()
			assert.Equal(t, testCase.wantMaxSent, sent)
		})
	}
}

func TestARequiredValueRefusesWhatIsNotItsNumber(t *testing.T) {
	var decoded body

	require.Error(t, json.Unmarshal([]byte(`{"min":"high"}`), &decoded))
	require.Error(t, json.Unmarshal([]byte(`{"max":1.5}`), &decoded))
}

func TestARequiredValueIsWrittenAsItsNumber(t *testing.T) {
	encoded, err := json.Marshal(body{Min: wire.Of(80.0), Max: wire.Of(int32(0))})

	require.NoError(t, err)
	assert.JSONEq(t, `{"min":80,"max":0}`, string(encoded))
}

func TestAValueThatWasNotSentIsWrittenAsNull(t *testing.T) {
	encoded, err := json.Marshal(body{})

	require.NoError(t, err)
	assert.JSONEq(t, `{"min":null,"max":null}`, string(encoded))
}
