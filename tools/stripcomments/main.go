package main

import (
	"bytes"
	"fmt"
	"go/format"
	"go/scanner"
	"go/token"
	"os"
	"regexp"
	"strings"
)

const (
	minArgCount    = 2
	exitUsageError = 2
	exitFailure    = 1
	filePermission = 0o644
	trimmedChars   = " \t\r\n"
)

var (
	generatedHeader   = regexp.MustCompile(`^// Code generated .* DO NOT EDIT\.$`)
	directivePrefixes = []string{"//go:", "//line ", "//export "}
)

func main() { os.Exit(execute()) }

func execute() int {
	if len(os.Args) < minArgCount {
		fmt.Fprintln(os.Stderr, "usage: stripcomments <file.go>...")
		return exitUsageError
	}

	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return exitFailure
	}
	return 0
}

func run(paths []string) error {
	for _, path := range paths {
		if err := stripFile(path); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	}
	return nil
}

func stripFile(path string) error {
	src, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read: %w", err)
	}

	stripped, err := stripSource(src)
	if err != nil {
		return err
	}

	if err := os.WriteFile(path, stripped, filePermission); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	return nil
}

func stripSource(src []byte) ([]byte, error) {
	rebuilt := rebuild(src, removalMask(src))

	formatted, err := format.Source(rebuilt)
	if err != nil {
		return nil, fmt.Errorf("format: %w", err)
	}
	return formatted, nil
}

func keepComment(text string) bool {
	if generatedHeader.MatchString(text) {
		return true
	}
	for _, prefix := range directivePrefixes {
		if strings.HasPrefix(text, prefix) {
			return true
		}
	}
	return false
}

func removalMask(src []byte) []bool {
	fileSet := token.NewFileSet()
	tokenFile := fileSet.AddFile("", fileSet.Base(), len(src))

	var scan scanner.Scanner
	scan.Init(tokenFile, src, nil, scanner.ScanComments)

	mask := make([]bool, len(src))
	for {
		pos, tok, literal := scan.Scan()
		if tok == token.EOF {
			return mask
		}
		if tok != token.COMMENT || keepComment(literal) {
			continue
		}
		start := tokenFile.Offset(pos)
		for offset := start; offset < start+len(literal) && offset < len(mask); offset++ {
			mask[offset] = true
		}
	}
}

func rebuild(src []byte, mask []bool) []byte {
	var out bytes.Buffer
	lineStart := 0
	for _, line := range bytes.SplitAfter(src, []byte("\n")) {
		kept, touched := cutLine(line, mask[lineStart:lineStart+len(line)])
		lineStart += len(line)

		if !touched {
			out.Write(line)
			continue
		}
		body := bytes.TrimRight(kept, trimmedChars)
		if len(bytes.TrimSpace(body)) == 0 {
			continue
		}
		out.Write(body)
		if bytes.HasSuffix(line, []byte("\n")) {
			out.WriteByte('\n')
		}
	}
	return out.Bytes()
}

func cutLine(line []byte, mask []bool) ([]byte, bool) {
	kept := make([]byte, 0, len(line))
	touched := false
	for index, char := range line {
		if mask[index] {
			touched = true
			continue
		}
		kept = append(kept, char)
	}
	return kept, touched
}
