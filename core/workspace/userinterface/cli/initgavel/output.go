package initgavel

import (
	"fmt"
	"io"
)

func write(writer io.Writer, text string) error {
	if _, err := fmt.Fprint(writer, text); err != nil {
		return fmt.Errorf("write output: %w", err)
	}
	return nil
}

func writef(writer io.Writer, format string, args ...any) error {
	if _, err := fmt.Fprintf(writer, format, args...); err != nil {
		return fmt.Errorf("write output: %w", err)
	}
	return nil
}
