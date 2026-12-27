package user

import (
	"fmt"
	"net/mail"
	"strings"
	"unicode"
)

const MaxEmailLength = 254

type Email struct {
	value string
}

func (email Email) IsZero() bool { return email.value == "" }

func NewEmail(raw string) (Email, error) {
	normalised := strings.ToLower(strings.TrimSpace(raw))
	if normalised == "" {
		return Email{}, fmt.Errorf("%w: must not be empty", ErrInvalidEmail)
	}
	if containsWhitespace(normalised) {
		return Email{}, fmt.Errorf("%w: must not contain whitespace", ErrInvalidEmail)
	}
	local, domain, ok := splitOnceAtSign(normalised)
	if !ok {
		return Email{}, fmt.Errorf("%w: must contain exactly one '@'", ErrInvalidEmail)
	}
	if local == "" {
		return Email{}, fmt.Errorf("%w: missing local part", ErrInvalidEmail)
	}
	if domain == "" {
		return Email{}, fmt.Errorf("%w: missing domain", ErrInvalidEmail)
	}
	if !strings.Contains(domain, ".") {
		return Email{}, fmt.Errorf("%w: domain must contain a dot", ErrInvalidEmail)
	}
	if len(normalised) > MaxEmailLength {
		return Email{}, fmt.Errorf("%w: must have at most %d characters", ErrInvalidEmail, MaxEmailLength)
	}
	parsed, err := mail.ParseAddress(normalised)
	if err != nil || parsed.Address != normalised {
		return Email{}, fmt.Errorf("%w: %q is not an address that the API accepts", ErrInvalidEmail, normalised)
	}
	return Email{value: normalised}, nil
}

func ReconstituteEmail(stored string) (Email, error) {
	normalised := strings.ToLower(strings.TrimSpace(stored))
	if normalised == "" {
		return Email{}, fmt.Errorf("%w: a stored email must not be empty", ErrInvalidEmail)
	}
	return Email{value: normalised}, nil
}

func (email Email) String() string { return email.value }

func (email Email) Equal(other Email) bool { return email.value == other.value }

func containsWhitespace(s string) bool {
	for _, r := range s {
		if unicode.IsSpace(r) {
			return true
		}
	}
	return false
}

func splitOnceAtSign(s string) (local, domain string, ok bool) {
	local, domain, ok = strings.Cut(s, "@")
	if !ok {
		return "", "", false
	}
	if strings.ContainsRune(domain, '@') {
		return "", "", false
	}
	return local, domain, true
}
