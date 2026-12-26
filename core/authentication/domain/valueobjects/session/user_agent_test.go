package session_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
)

func TestNewUserAgentKeepsTheValueVerbatim(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{name: "browser", input: "Mozilla/5.0 (X11; Linux x86_64)"},
		{name: "empty accepted", input: ""},
		{name: "not trimmed", input: " curl/8 "},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			got := session.NewUserAgent(tcase.input)

			assert.Equal(t, tcase.input, got.String())
		})
	}
}

func TestUserAgentEqual(t *testing.T) {
	assert.True(t, session.NewUserAgent("a").Equal(session.NewUserAgent("a")))
	assert.False(t, session.NewUserAgent("a").Equal(session.NewUserAgent("b")))
}
