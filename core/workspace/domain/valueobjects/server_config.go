package valueobjects

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/usegavel/gavel/core/platform/domain/tokentext"
)

type ServerConfig struct {
	url   string
	token string
}

func NewServerConfig(address, token string) (ServerConfig, error) {
	if address == "" && token == "" {
		return ServerConfig{}, nil
	}
	if address == "" {
		return ServerConfig{}, fmt.Errorf("%w: a token is written without a url", ErrInvalidServer)
	}
	if err := checkAddress(address); err != nil {
		return ServerConfig{}, err
	}
	return ServerConfig{url: address, token: token}, nil
}

func (s ServerConfig) GivenByHand(address, token string) (ServerConfig, error) {
	if address == "" {
		address = s.url
	}
	if address == "" {
		return ServerConfig{}, nil
	}
	if token == "" && sameServer(address, s.url) {
		token = s.token
	}
	return NewServerConfig(address, token)
}

func sameServer(address, other string) bool {
	if address == "" || other == "" {
		return false
	}
	return identityOf(address) == identityOf(other)
}

func identityOf(address string) string {
	scheme, rest, found := strings.Cut(address, "://")
	if !found {
		return address
	}
	authority, path, _ := strings.Cut(rest, "/")
	return strings.ToLower(scheme) + "://" + strings.ToLower(authority) + "/" + strings.TrimRight(path, "/")
}

func checkAddress(address string) error {
	if tokentext.Text(address).Has() {
		return fmt.Errorf("%w: a Gavel token is written in the address: the token goes in server.token, or better in GAVEL_TOKEN, and it must be revoked if it was committed or shared", ErrInvalidServer)
	}
	if strings.TrimSpace(address) != address {
		return fmt.Errorf("%w: %s must not have blanks around it", ErrInvalidServer, describe(address))
	}
	lower := strings.ToLower(address)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return fmt.Errorf("%w: %s must start with http:// or https://", ErrInvalidServer, describe(address))
	}
	if strings.ContainsAny(address, "?#") {
		return fmt.Errorf("%w: the address must not have a query or a fragment", ErrInvalidServer)
	}
	authority, _, _ := strings.Cut(address[strings.Index(address, "://")+len("://"):], "/")
	if strings.Contains(authority, "@") {
		return fmt.Errorf("%w: the address must not carry a user or a password: the token goes in token", ErrInvalidServer)
	}
	parsed, err := url.Parse(address)
	if err != nil {
		return fmt.Errorf("%w: %s is not a valid URL", ErrInvalidServer, describe(address))
	}
	if parsed.Hostname() == "" {
		return fmt.Errorf("%w: %s must name a host", ErrInvalidServer, describe(address))
	}
	return nil
}

func describe(address string) string {
	if strings.ContainsAny(address, "@?#") {
		return "the address"
	}
	return fmt.Sprintf("the address %q", address)
}

func (s ServerConfig) URL() string        { return s.url }
func (s ServerConfig) Token() string      { return s.token }
func (s ServerConfig) IsConfigured() bool { return s.url != "" }
