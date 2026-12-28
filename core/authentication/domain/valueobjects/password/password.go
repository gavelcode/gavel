package password

import (
	"fmt"
	"log/slog"
	"strings"
	"unicode/utf8"

	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/redaction"
)

const minLength = 8

const Redacted = redaction.Text

type Password struct {
	value string
}

func NewPassword(raw string) (Password, error) {
	if strings.TrimSpace(raw) == "" {
		return Password{}, fmt.Errorf("%w: password must not be blank", ErrInvalid)
	}
	if utf8.RuneCountInString(raw) < minLength {
		return Password{}, fmt.Errorf("%w: password must be at least %d characters", ErrInvalid, minLength)
	}
	return Password{value: raw}, nil
}

func (p Password) Reveal() string { return p.value }

func (p Password) IsZero() bool { return p.value == "" }

func (p Password) Equal(other Password) bool { return p.value == other.value }

func (p Password) String() string { return Redacted }

func (p Password) GoString() string { return Redacted }

func (p Password) LogValue() slog.Value { return slog.StringValue(Redacted) }

func (p Password) MarshalText() ([]byte, error) { return []byte(Redacted), nil }

func (p Password) MarshalJSON() ([]byte, error) { return []byte(`"` + Redacted + `"`), nil }

func (p Password) Format(state fmt.State, _ rune) {
	if _, err := state.Write([]byte(Redacted)); err != nil {
		return
	}
}
