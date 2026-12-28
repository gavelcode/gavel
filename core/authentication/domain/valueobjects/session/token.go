package session

import (
	"encoding/base64"
	"fmt"
	"log/slog"
	"strings"

	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/redaction"
)

const sessionTokenLen = 43

type Token struct {
	value string
}

func (t Token) IsZero() bool { return t.value == "" }

func NewToken(raw string) (Token, error) {
	if strings.TrimSpace(raw) == "" {
		return Token{}, fmt.Errorf("%w: session token must not be empty", ErrInvalid)
	}
	if len(raw) != sessionTokenLen {
		return Token{}, fmt.Errorf("%w: session token must be %d characters", ErrInvalid, sessionTokenLen)
	}
	if _, err := base64.RawURLEncoding.DecodeString(raw); err != nil {
		return Token{}, fmt.Errorf("%w: session token must be url-safe base64 (no padding): %w", ErrInvalid, err)
	}
	return Token{value: raw}, nil
}

func (t Token) Reveal() string { return t.value }

func (t Token) String() string { return redaction.Text }

func (t Token) GoString() string { return redaction.Text }

func (t Token) LogValue() slog.Value { return slog.StringValue(redaction.Text) }

func (t Token) MarshalText() ([]byte, error) { return []byte(redaction.Text), nil }

func (t Token) MarshalJSON() ([]byte, error) { return []byte(`"` + redaction.Text + `"`), nil }

func (t Token) Format(state fmt.State, _ rune) {
	if _, err := state.Write([]byte(redaction.Text)); err != nil {
		return
	}
}

func (t Token) Equal(other Token) bool { return t.value == other.value }
