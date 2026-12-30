package valueobjects_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects"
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
		{"portWithoutHost", "http://:8080", `invalid server: the address "http://:8080" must name a host`},
		{"trailingBlankAfterPort", "http://localhost:8080 ", `invalid server: the address "http://localhost:8080 " must not have blanks around it`},
		{"queryWithoutPath", "https://host?", "invalid server: the address must not have a query or a fragment"},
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

func declaredServer(t *testing.T, address, token string) valueobjects.ServerConfig {
	t.Helper()
	server, err := valueobjects.NewServerConfig(address, token)
	require.NoError(t, err)
	return server
}

func TestGivenByHand_TheTokenWrittenForAServerGoesOnlyToThatServer(t *testing.T) {
	tests := []struct {
		name          string
		declaredURL   string
		declaredToken string
		givenURL      string
		givenToken    string
		wantURL       string
		wantToken     string
	}{
		{"nothingGivenKeepsWhatIsDeclared", "https://gavel.example.com", "file-token", "", "", "https://gavel.example.com", "file-token"},
		{"declaredWithoutTokenAndNothingGiven", "https://gavel.example.com", "", "", "", "https://gavel.example.com", ""},
		{"aTokenGivenWinsOverTheDeclaredOne", "https://gavel.example.com", "file-token", "", "hand-token", "https://gavel.example.com", "hand-token"},
		{"aTokenGivenCompletesTheDeclaredAddress", "https://gavel.example.com", "", "", "hand-token", "https://gavel.example.com", "hand-token"},
		{"theSameAddressGivenKeepsTheDeclaredToken", "https://gavel.example.com", "file-token", "https://gavel.example.com", "", "https://gavel.example.com", "file-token"},
		{"theSameAddressWithASlashKeepsTheDeclaredToken", "https://gavel.example.com", "file-token", "https://gavel.example.com/", "", "https://gavel.example.com/", "file-token"},
		{"theDeclaredAddressWithASlashMatchesToo", "https://gavel.example.com/", "file-token", "https://gavel.example.com", "", "https://gavel.example.com", "file-token"},
		{"schemeAndHostWithoutCaseMatch", "https://gavel.example.com", "file-token", "HTTPS://Gavel.Example.COM", "", "HTTPS://Gavel.Example.COM", "file-token"},
		{"theSameAddressAndATokenGivenTheTokenGivenWins", "https://gavel.example.com", "file-token", "https://gavel.example.com", "hand-token", "https://gavel.example.com", "hand-token"},
		{"anotherAddressNeverGetsTheDeclaredToken", "https://gavel.example.com", "file-token", "https://other.example.com", "", "https://other.example.com", ""},
		{"anotherAddressGetsTheTokenGiven", "https://gavel.example.com", "file-token", "https://other.example.com", "hand-token", "https://other.example.com", "hand-token"},
		{"anotherPortIsAnotherServer", "https://gavel.example.com", "file-token", "https://gavel.example.com:8443", "", "https://gavel.example.com:8443", ""},
		{"anotherSchemeIsAnotherServer", "https://gavel.example.com", "file-token", "http://gavel.example.com", "", "http://gavel.example.com", ""},
		{"anotherPathIsAnotherServer", "https://gavel.example.com/a", "file-token", "https://gavel.example.com/b", "", "https://gavel.example.com/b", ""},
		{"thePathKeepsItsCase", "https://gavel.example.com/Gavel", "file-token", "https://gavel.example.com/gavel", "", "https://gavel.example.com/gavel", ""},
		{"nothingDeclaredTakesWhatIsGiven", "", "", "https://other.example.com", "hand-token", "https://other.example.com", "hand-token"},
		{"nothingDeclaredAndNoTokenGiven", "", "", "https://other.example.com", "", "https://other.example.com", ""},
	}
	for _, scenario := range tests {
		t.Run(scenario.name, func(t *testing.T) {
			declared := declaredServer(t, scenario.declaredURL, scenario.declaredToken)

			server, err := declared.GivenByHand(scenario.givenURL, scenario.givenToken)

			require.NoError(t, err)
			assert.True(t, server.IsConfigured())
			assert.Equal(t, scenario.wantURL, server.URL())
			assert.Equal(t, scenario.wantToken, server.Token())
		})
	}
}

func TestGivenByHand_WithoutAnAddressDeclaredNorGivenThereIsNoServer(t *testing.T) {
	for _, token := range []string{"", "hand-token"} {
		server, err := declaredServer(t, "", "").GivenByHand("", token)

		require.NoError(t, err)
		assert.False(t, server.IsConfigured())
		assert.Empty(t, server.URL())
		assert.Empty(t, server.Token())
	}
}

func TestGivenByHand_AnAddressGivenObeysTheRulesOfAnAddressWritten(t *testing.T) {
	for _, address := range []string{"localhost:8080", "https://", " https://x", "https://x?y", "https://user:secret@host", "ftp://gavel.example.com"} {
		t.Run(address, func(t *testing.T) {
			declared := declaredServer(t, "https://gavel.example.com", "file-token")
			_, wanted := valueobjects.NewServerConfig(address, "hand-token")

			_, err := declared.GivenByHand(address, "hand-token")

			require.ErrorIs(t, err, valueobjects.ErrInvalidServer)
			assert.Equal(t, failure.Validation, failure.Of(err))
			assert.EqualError(t, err, wanted.Error())
		})
	}
}

func TestGivenByHand_NoErrorPrintsATokenNorWhatTheAddressCarries(t *testing.T) {
	declared := declaredServer(t, "https://gavel.example.com", "file-token")
	for _, address := range []string{"https://user:secret@host", "https://host?token=secret", "localhost:8080"} {
		_, err := declared.GivenByHand(address, "hand-token")

		require.Error(t, err)
		assert.NotContains(t, err.Error(), "secret")
		assert.NotContains(t, err.Error(), "hand-token")
		assert.NotContains(t, err.Error(), "file-token")
	}
}

func TestGivenByHand_DoesNotChangeWhatWasDeclared(t *testing.T) {
	declared := declaredServer(t, "https://gavel.example.com", "file-token")

	_, err := declared.GivenByHand("https://other.example.com", "hand-token")

	require.NoError(t, err)
	assert.Equal(t, "https://gavel.example.com", declared.URL())
	assert.Equal(t, "file-token", declared.Token())
}

const writtenByMistake = "gav_Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3x"

func TestNewServerConfig_RefusesATokenInTheAddressAndNeverShowsIt(t *testing.T) {
	for _, address := range []string{
		writtenByMistake,
		"https://" + writtenByMistake,
		"https://host.example/" + writtenByMistake,
		"https://host.example/api/" + writtenByMistake + "/v1",
		"https://" + writtenByMistake + ".example",
		"*" + writtenByMistake,
		" " + writtenByMistake,
		"ftp://" + writtenByMistake,
	} {
		_, err := valueobjects.NewServerConfig(address, "")

		require.ErrorIs(t, err, valueobjects.ErrInvalidServer, address)
		assert.NotContains(t, err.Error(), "Ab3Ab3", address)
		assert.Contains(t, err.Error(), "the token goes in server.token, or better in GAVEL_TOKEN", address)
		assert.Contains(t, err.Error(), "revoked", address)
	}
}

func TestGivenByHand_RefusesATokenInTheAddressAndNeverShowsIt(t *testing.T) {
	declared := declaredServer(t, "https://gavel.example.com", "file-token")

	_, err := declared.GivenByHand("https://host.example/"+writtenByMistake, "")

	require.ErrorIs(t, err, valueobjects.ErrInvalidServer)
	assert.NotContains(t, err.Error(), "Ab3Ab3")
}

func TestNewServerConfig_AnAddressWithWhatOnlyLooksLikeTheBeginningOfATokenIsGood(t *testing.T) {
	for _, address := range []string{"https://gav_api.example", "https://host.example/my_gav_shop/api", "https://host.example/gav_"} {
		_, err := valueobjects.NewServerConfig(address, "")

		assert.NoError(t, err, address)
	}
}

func TestNewServerConfig_StillQuotesAnAddressThatIsNotAToken(t *testing.T) {
	_, err := valueobjects.NewServerConfig("localhost:8080", "")

	require.Error(t, err)
	assert.Contains(t, err.Error(), `"localhost:8080"`)
}
