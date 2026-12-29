package catalog

import (
	"path"
	"slices"
	"strings"
)

type reading struct {
	extensions []string
	attributes []string
}

var (
	sourcesOnly      = []string{"srcs"}
	everyInputOfRule = []string{"srcs", "data", "compile_data"}
)

var readings = map[string]reading{
	"go":         {extensions: []string{".go"}, attributes: sourcesOnly},
	"python":     {extensions: []string{".py"}, attributes: sourcesOnly},
	"java":       {extensions: []string{".java"}, attributes: sourcesOnly},
	"rust":       {extensions: []string{".rs"}, attributes: sourcesOnly},
	"typescript": {extensions: []string{".ts", ".tsx"}, attributes: sourcesOnly},
}

func AttributesReading(selection map[string][]string, file string) []string {
	if len(selection) == 0 {
		return sourcesOnly
	}
	extension := strings.ToLower(path.Ext(file))
	var attributes []string
	for language, tools := range selection {
		if len(tools) == 0 {
			continue
		}
		for _, attribute := range attributesOf(language, extension) {
			if !slices.Contains(attributes, attribute) {
				attributes = append(attributes, attribute)
			}
		}
	}
	return orderedLike(everyInputOfRule, attributes)
}

func attributesOf(language, extension string) []string {
	if language == CommonTooling {
		return everyInputOfRule
	}
	read, known := readings[language]
	if !known || !slices.Contains(read.extensions, extension) {
		return nil
	}
	return read.attributes
}

func orderedLike(order, attributes []string) []string {
	var ordered []string
	for _, attribute := range order {
		if slices.Contains(attributes, attribute) {
			ordered = append(ordered, attribute)
		}
	}
	return ordered
}
