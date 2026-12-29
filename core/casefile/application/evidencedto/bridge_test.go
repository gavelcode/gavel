package evidencedto_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
)

func TestOnlyTheBridgeProvenanceIsABridge(t *testing.T) {
	assert.True(t, evidencedto.IsBridge("bridge"))
	assert.False(t, evidencedto.IsBridge("catalog"))
	assert.False(t, evidencedto.IsBridge(""))
}

func TestTheBridgeLabelSaysGavelDoesNotGuaranteeIt(t *testing.T) {
	assert.Equal(t, "bridge — not guaranteed by gavel", evidencedto.BridgeLabel)
}

func TestAFindingWithoutProvenanceCameFromTheCatalog(t *testing.T) {
	assert.Equal(t, "catalog", evidencedto.ProvenanceName(""))
	assert.Equal(t, "catalog", evidencedto.ProvenanceName("catalog"))
	assert.Equal(t, "bridge", evidencedto.ProvenanceName("bridge"))
}
