package validate

import (
	"fmt"
	"io"
)

func writef(writer io.Writer, format string, args ...any) error {
	if _, err := fmt.Fprintf(writer, format, args...); err != nil {
		return fmt.Errorf("write output: %w", err)
	}
	return nil
}
