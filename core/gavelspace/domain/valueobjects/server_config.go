package valueobjects

import (
	"fmt"
	"net/url"
	"strings"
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
		return ServerConfig{}, invalidServer("server.token is written without server.url")
	}
	if err := checkAddress(address); err != nil {
		return ServerConfig{}, err
	}
	return ServerConfig{url: address, token: token}, nil
}

func checkAddress(address string) error {
	if strings.TrimSpace(address) != address {
		return invalidServer(fmt.Sprintf("server.url %q must not have blanks around it", address))
	}
	lower := strings.ToLower(address)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return invalidServer(fmt.Sprintf("server.url %q must start with http:// or https://", address))
	}
	parsed, err := url.Parse(address)
	if err != nil {
		return invalidServer(fmt.Sprintf("server.url %q is not a valid URL", address))
	}
	if parsed.Hostname() == "" {
		return invalidServer(fmt.Sprintf("server.url %q must name a host", address))
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" || strings.ContainsAny(address, "?#") {
		return invalidServer(fmt.Sprintf("server.url %q must not have a query or a fragment", address))
	}
	return nil
}

func (s ServerConfig) URL() string        { return s.url }
func (s ServerConfig) Token() string      { return s.token }
func (s ServerConfig) IsConfigured() bool { return s.url != "" }

type serverFault string

func invalidServer(reason string) error { return serverFault(reason) }

func (f serverFault) Error() string { return string(f) }

func (f serverFault) Unwrap() error { return ErrInvalidServer }
