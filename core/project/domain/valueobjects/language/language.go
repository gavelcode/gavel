package language

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Language struct {
	name string
}

func NewLanguage(name string) (Language, error) {
	if strings.TrimSpace(name) == "" {
		return Language{}, fmt.Errorf("%w: must not be empty", ErrInvalidLanguage)
	}
	trimmed := strings.TrimSpace(name)
	if !utf8.ValidString(trimmed) {
		return Language{}, fmt.Errorf("%w: language is not valid UTF-8", ErrInvalidLanguage)
	}
	for _, r := range trimmed {
		if unicode.IsControl(r) {
			return Language{}, fmt.Errorf("%w: language %q has a control character", ErrInvalidLanguage, trimmed)
		}
	}
	return Language{name: strings.ToLower(trimmed)}, nil
}

func (l Language) String() string {
	return l.name
}

func (l Language) IsZero() bool {
	return l.name == ""
}

func (l Language) Equal(other Language) bool {
	return l.name == other.name
}
