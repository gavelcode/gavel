package apitoken

import (
	"encoding/base64"
	"fmt"
	"log/slog"
	"strings"

	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/redaction"
	"github.com/usegavel/gavel/core/platform/domain/tokentext"
)

const (
	apiTokenSecretPrefix   = tokentext.Prefix
	apiTokenSecretBodyLen  = 43
	apiTokenSecretTotalLen = len(apiTokenSecretPrefix) + apiTokenSecretBodyLen
	apiTokenPrefixLen      = 12
	apiTokenHashLen        = 64
)

type Secret struct {
	value string
}

func (s Secret) IsZero() bool { return s.value == "" }

func NewSecret(raw string) (Secret, error) {
	if raw == "" {
		return Secret{}, fmt.Errorf("%w: secret must not be empty", ErrInvalid)
	}
	if len(raw) != apiTokenSecretTotalLen {
		return Secret{}, fmt.Errorf("%w: secret must be %d characters", ErrInvalid, apiTokenSecretTotalLen)
	}
	if !strings.HasPrefix(raw, apiTokenSecretPrefix) {
		return Secret{}, fmt.Errorf("%w: secret must start with %q", ErrInvalid, apiTokenSecretPrefix)
	}
	body := raw[len(apiTokenSecretPrefix):]
	if _, err := base64.RawURLEncoding.DecodeString(body); err != nil {
		return Secret{}, fmt.Errorf("%w: secret body must be url-safe base64 (no padding): %w", ErrInvalid, err)
	}
	return Secret{value: raw}, nil
}

func NewSecretFromRandom(random string) (Secret, error) {
	return NewSecret(apiTokenSecretPrefix + random)
}

func (s Secret) Reveal() string { return s.value }

func (s Secret) String() string { return redaction.Text }

func (s Secret) GoString() string { return redaction.Text }

func (s Secret) LogValue() slog.Value { return slog.StringValue(redaction.Text) }

func (s Secret) MarshalText() ([]byte, error) { return []byte(redaction.Text), nil }

func (s Secret) MarshalJSON() ([]byte, error) { return []byte(`"` + redaction.Text + `"`), nil }

func (s Secret) Format(state fmt.State, _ rune) {
	if _, err := state.Write([]byte(redaction.Text)); err != nil {
		return
	}
}

func (s Secret) Prefix() string {
	if len(s.value) < apiTokenPrefixLen {
		return s.value
	}
	return s.value[:apiTokenPrefixLen]
}

func (s Secret) Equal(other Secret) bool { return s.value == other.value }
