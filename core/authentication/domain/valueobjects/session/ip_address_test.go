package session_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
)

func TestNewIPAddressKeepsTheValueVerbatim(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{name: "ipv4", input: "203.0.113.7"},
		{name: "ipv6", input: "2001:db8::1"},
		{name: "empty accepted", input: ""},
		{name: "not trimmed", input: " 10.0.0.1 "},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			got := session.NewIPAddress(tcase.input)

			assert.Equal(t, tcase.input, got.String())
		})
	}
}

func TestIPAddressEqual(t *testing.T) {
	assert.True(t, session.NewIPAddress("1.1.1.1").Equal(session.NewIPAddress("1.1.1.1")))
	assert.False(t, session.NewIPAddress("1.1.1.1").Equal(session.NewIPAddress("2.2.2.2")))
}
