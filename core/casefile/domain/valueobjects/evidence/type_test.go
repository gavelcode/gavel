package evidence_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
)

func TestEvidenceTypeString(t *testing.T) {
	tests := []struct {
		name     string
		typ      evidence.Type
		expected string
	}{
		{name: "source_code", typ: evidence.TypeSourceCode, expected: "source_code"},
		{name: "security", typ: evidence.TypeSecurity, expected: "security"},
		{name: "supply_chain", typ: evidence.TypeSupplyChain, expected: "supply_chain"},
		{name: "coverage", typ: evidence.TypeCoverage, expected: "coverage"},
		{name: "architecture", typ: evidence.TypeArchitecture, expected: "architecture"},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			assert.Equal(t, tcase.expected, tcase.typ.String())
		})
	}
}

func TestEvidenceTypeEqual(t *testing.T) {
	assert.True(t, evidence.TypeSecurity.Equal(evidence.TypeSecurity))
	assert.False(t, evidence.TypeSecurity.Equal(evidence.TypeSourceCode))
	assert.False(t, evidence.TypeSecurity.Equal(evidence.Type{}))
}
