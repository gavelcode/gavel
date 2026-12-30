package promises

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	"gopkg.in/yaml.v3"
)

func decodeProblems(file string, err error) []string {
	var typed *yaml.TypeError
	if !errors.As(err, &typed) {
		return []string{fmt.Sprintf("%s is not valid YAML (%v): fix its syntax", file, err)}
	}
	out := make([]string, 0, len(typed.Errors))
	for _, message := range typed.Errors {
		out = append(out, fmt.Sprintf("%s: %s: remove the key or fix the value", file, message))
	}
	return out
}

func decodeOne[T any](file string, data []byte) (T, bool, []string) {
	var value T
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	err := decoder.Decode(&value)
	if errors.Is(err, io.EOF) {
		return value, false, nil
	}
	if err != nil {
		return value, true, decodeProblems(file, err)
	}
	var extra yaml.Node
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return value, true, []string{fmt.Sprintf("%s has a second YAML document: keep one document and remove the ---", file)}
	}
	return value, true, nil
}
