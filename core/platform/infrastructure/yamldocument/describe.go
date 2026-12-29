package yamldocument

import (
	"errors"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

const nearestDistance = 2

var (
	unknownKeyRe = regexp.MustCompile(`^line (\d+): field (\S+) not found in type (\S+)$`)
	wrongKindRe  = regexp.MustCompile("^line (\\d+): cannot unmarshal (\\S+) `?(.*?)`? into (.+)$")
)

func Describe(err error, shapes ...any) error {
	if errors.Is(err, io.EOF) {
		return errors.New("the file is empty")
	}
	var typed *yaml.TypeError
	if !errors.As(err, &typed) {
		return errors.New(strings.TrimPrefix(err.Error(), "yaml: "))
	}
	keys := make(map[string][]string)
	for _, shape := range shapes {
		collectKeys(reflect.TypeOf(shape), keys)
	}
	messages := make([]string, 0, len(typed.Errors))
	for _, message := range typed.Errors {
		messages = append(messages, describeOne(message, keys))
	}
	return errors.New(strings.Join(messages, "; "))
}

func describeOne(message string, keys map[string][]string) string {
	if match := unknownKeyRe.FindStringSubmatch(message); match != nil {
		text := fmt.Sprintf("line %s: the key %q is not one this file knows", match[1], match[2])
		if nearest := nearestKey(match[2], keys[match[3]]); nearest != "" {
			text += fmt.Sprintf("; the nearest one is %q", nearest)
		}
		return text
	}
	if match := wrongKindRe.FindStringSubmatch(message); match != nil {
		return fmt.Sprintf("line %s: %q cannot be read as %s", match[1], match[3], expectedKind(match[4]))
	}
	return message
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

func nearestKey(written string, known []string) string {
	best, bestDistance := "", nearestDistance+1
	for _, key := range known {
		distance := editDistance(written, key)
		if distance < bestDistance {
			best, bestDistance = key, distance
		}
	}
	return best
}

func editDistance(a, b string) int {
	previous := make([]int, len(b)+1)
	for column := range previous {
		previous[column] = column
	}
	for row := 1; row <= len(a); row++ {
		current := make([]int, len(b)+1)
		current[0] = row
		for column := 1; column <= len(b); column++ {
			cost := 1
			if a[row-1] == b[column-1] {
				cost = 0
			}
			current[column] = min(previous[column]+1, current[column-1]+1, previous[column-1]+cost)
		}
		previous = current
	}
	return previous[len(b)]
}

func collectKeys(shape reflect.Type, keys map[string][]string) {
	for shape.Kind() == reflect.Pointer || shape.Kind() == reflect.Slice || shape.Kind() == reflect.Array || shape.Kind() == reflect.Map {
		shape = shape.Elem()
	}
	if shape.Kind() != reflect.Struct {
		return
	}
	if _, seen := keys[shape.String()]; seen {
		return
	}
	names := []string{}
	keys[shape.String()] = names
	for index := range shape.NumField() {
		field := shape.Field(index)
		name := strings.Split(field.Tag.Get("yaml"), ",")[0]
		if name == "-" {
			continue
		}
		if name == "" {
			name = strings.ToLower(field.Name)
		}
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
		collectKeys(field.Type, keys)
	}
	keys[shape.String()] = names
}
