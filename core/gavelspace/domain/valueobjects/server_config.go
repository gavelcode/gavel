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
		return invalidServer(fmt.Sprintf("%s must not have blanks around it", describe(address)))
	}
	lower := strings.ToLower(address)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return invalidServer(fmt.Sprintf("%s must start with http:// or https://", describe(address)))
	}
	if strings.ContainsAny(address, "?#") {
		return invalidServer("server.url must not have a query or a fragment")
	}
	authority, _, _ := strings.Cut(address[strings.Index(address, "://")+len("://"):], "/")
	if strings.Contains(authority, "@") {
		return invalidServer("server.url must not carry a user or a password: the token goes in server.token")
	}
	parsed, err := url.Parse(address)
	if err != nil {
		return invalidServer(fmt.Sprintf("%s is not a valid URL", describe(address)))
	}
	if parsed.Hostname() == "" {
		return invalidServer(fmt.Sprintf("%s must name a host", describe(address)))
	}
	return nil
}

func describe(address string) string {
	if strings.ContainsAny(address, "@?#") {
		return "server.url"
	}
	return fmt.Sprintf("server.url %q", address)
}

func (s ServerConfig) URL() string        { return s.url }
func (s ServerConfig) Token() string      { return s.token }
func (s ServerConfig) IsConfigured() bool { return s.url != "" }

type serverFault string

func invalidServer(reason string) error { return serverFault(reason) }

func (f serverFault) Error() string { return string(f) }

func (f serverFault) Unwrap() error { return ErrInvalidServer }
