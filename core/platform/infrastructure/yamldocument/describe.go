package yamldocument

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/usegavel/gavel/core/platform/domain/tokentext"
)

var (
	unknownKeyRe = regexp.MustCompile(`^line (\d+): field (\S+) not found in type (\S+)$`)
	wrongKindRe  = regexp.MustCompile("^line (\\d+): cannot unmarshal (\\S+?)(?: `(.*?)`)? into (.+)$")
	unknownAlias = regexp.MustCompile(`unknown anchor '(.*)' referenced$`)
)

const aliasAdvice = "a value that starts with * is an alias and must go between quotes"

func Describe(err error) error {
	if errors.Is(err, io.EOF) {
		return errors.New("the file is empty")
	}
	var typed *yaml.TypeError
	if !errors.As(err, &typed) {
		return errors.New(withoutLibrary(err.Error()))
	}
	messages := make([]string, 0, len(typed.Errors))
	for _, message := range typed.Errors {
		messages = append(messages, describeOne(message))
	}
	return errors.New(strings.Join(messages, "; "))
}

func withoutLibrary(message string) string {
	if found := unknownAlias.FindStringSubmatch(message); found != nil {
		return fmt.Sprintf("the alias %s is not defined anywhere: %s", tokentext.Text("*"+found[1]).Hide(), aliasAdvice)
	}
	return strings.TrimPrefix(message, "yaml: ")
}

func describeOne(message string) string {
	if match := unknownKeyRe.FindStringSubmatch(message); match != nil {
		return fmt.Sprintf("line %s: the key %q is not one this file knows", match[1], match[2])
	}
	if match := wrongKindRe.FindStringSubmatch(message); match != nil {
		return fmt.Sprintf("line %s: %s cannot be read as %s", match[1], found(match[2], match[3]), expectedKind(match[4]))
	}
	return message
}

func found(tag, value string) string {
	switch tag {
	case "!!seq":
		return "a list"
	case "!!map":
		return "a mapping"
	}
	return fmt.Sprintf("%q", value)
}

func expectedKind(goType string) string {
	switch {
	case strings.HasPrefix(goType, "[]"):
		return "a list"
	case strings.HasPrefix(goType, "map["), strings.Contains(goType, "DTO"):
		return "a mapping"
	case goType == "string":
		return "text"
	case goType == "bool":
		return "true or false"
	case strings.Contains(goType, "int"), strings.Contains(goType, "float"):
		return "a number"
	}
	return "a value of that place"
}
