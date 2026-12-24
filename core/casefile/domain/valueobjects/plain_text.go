package valueobjects

import (
	"fmt"
	"strings"
	"unicode"
)

func requirePlainText(field, value string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("%w: %s must not be empty", ErrInvalidCaseFile, field)
	}
	for _, r := range value {
		if !unicode.IsGraphic(r) {
			return fmt.Errorf("%w: %s %q has a character that is not printable", ErrInvalidCaseFile, field, value)
		}
	}
	return nil
}
