package valueobjects_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/shared/domain/failure"
)

func TestNewServerConfig_WithoutUrlNorTokenIsNotConfigured(t *testing.T) {
	server, err := valueobjects.NewServerConfig("", "")

	require.NoError(t, err)
	assert.False(t, server.IsConfigured())
	assert.Empty(t, server.URL())
	assert.Empty(t, server.Token())
}

func TestNewServerConfig_AcceptsAnAddressOverHttpOrHttps(t *testing.T) {
	for _, address := range []string{
		"http://localhost:8080",
		"https://gavel.example.com",
		"https://gavel.example.com/",
		"https://gavel.example.com/prefix/api",
		"HTTPS://Gavel.Example.com",
		"http://127.0.0.1:9000",
		"http://[::1]:9000",
	} {
		t.Run(address, func(t *testing.T) {
			server, err := valueobjects.NewServerConfig(address, "tok")

			require.NoError(t, err)
			assert.True(t, server.IsConfigured())
			assert.Equal(t, address, server.URL())
			assert.Equal(t, "tok", server.Token())
		})
	}
}

func TestNewServerConfig_AcceptsAnAddressWithoutToken(t *testing.T) {
	server, err := valueobjects.NewServerConfig("https://gavel.example.com", "")

	require.NoError(t, err)
	assert.True(t, server.IsConfigured())
	assert.Empty(t, server.Token())
}

func TestNewServerConfig_RefusesWhatIsNotAnHttpAddress(t *testing.T) {
	tests := []struct {
		name    string
		address string
		message string
	}{
		{"withoutScheme", "localhost:8080", `invalid server: the address "localhost:8080" must start with http:// or https://`},
		{"hostOnly", "gavel.example.com", `invalid server: the address "gavel.example.com" must start with http:// or https://`},
		{"otherScheme", "ftp://gavel.example.com", `invalid server: the address "ftp://gavel.example.com" must start with http:// or https://`},
		{"relative", "/api/v1", `invalid server: the address "/api/v1" must start with http:// or https://`},
		{"withoutHost", "https://", `invalid server: the address "https://" must name a host`},
		{"withoutHostButPath", "https:///api", `invalid server: the address "https:///api" must name a host`},
		{"leadingBlank", " https://gavel.example.com", `invalid server: the address " https://gavel.example.com" must not have blanks around it`},
		{"trailingBlank", "https://gavel.example.com\n", `invalid server: the address "https://gavel.example.com\n" must not have blanks around it`},
		{"onlyBlanks", "   ", `invalid server: the address "   " must not have blanks around it`},
		{"query", "https://gavel.example.com?x=1", "invalid server: the address must not have a query or a fragment"},
		{"fragment", "https://gavel.example.com/#top", "invalid server: the address must not have a query or a fragment"},
		{"emptyQuery", "https://gavel.example.com/?", "invalid server: the address must not have a query or a fragment"},
		{"notAUrl", "http://gavel.example.com:port", `invalid server: the address "http://gavel.example.com:port" is not a valid URL`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := valueobjects.NewServerConfig(tt.address, "tok")

			require.ErrorIs(t, err, valueobjects.ErrInvalidServer)
			require.EqualError(t, err, tt.message)
			assert.Equal(t, failure.Validation, failure.Of(err))
		})
	}
}

func TestNewServerConfig_ATokenWithoutAddressIsRefused(t *testing.T) {
	_, err := valueobjects.NewServerConfig("", "secret-token")

	require.ErrorIs(t, err, valueobjects.ErrInvalidServer)
	assert.EqualError(t, err, "invalid server: a token is written without a url")
}

func TestNewServerConfig_TheTokenNeverAppearsInAnError(t *testing.T) {
	for _, address := range []string{"", "localhost:8080", "https://", " https://x", "https://x?y"} {
		_, err := valueobjects.NewServerConfig(address, "secret-token")

		require.Error(t, err)
		assert.NotContains(t, err.Error(), "secret-token")
	}
}

func TestNewServerConfig_CredentialsInTheAddressNeverAppearInAnError(t *testing.T) {
	tests := []struct {
		address string
		message string
	}{
		{"https://user:secret@host", "invalid server: the address must not carry a user or a password: the token goes in token"},
		{"https://secret@host/path", "invalid server: the address must not carry a user or a password: the token goes in token"},
		{"http://user:sec%zzret@host", "invalid server: the address must not carry a user or a password: the token goes in token"},
		{"user:secret@host:8080", "invalid server: the address must start with http:// or https://"},
		{"https://host?token=secret", "invalid server: the address must not have a query or a fragment"},
		{"https://host#secret", "invalid server: the address must not have a query or a fragment"},
		{" https://user:secret@host", "invalid server: the address must not have blanks around it"},
	}
	for _, tt := range tests {
		t.Run(tt.address, func(t *testing.T) {
			_, err := valueobjects.NewServerConfig(tt.address, "tok")

			require.ErrorIs(t, err, valueobjects.ErrInvalidServer)
			require.EqualError(t, err, tt.message)
			assert.NotContains(t, err.Error(), "secret")
			assert.NotContains(t, err.Error(), "sec%zzret")
		})
	}
}
