package coverage

import "strings"

const (
	typescript = "typescript"
	javascript = "javascript"
)

type Language struct {
	name string
}

func NewLanguage(text string) Language {
	return Language{name: strings.ToLower(strings.TrimSpace(text))}
}

func LanguagesOf(texts []string) []Language {
	languages := make([]Language, 0, len(texts))
	for _, text := range texts {
		if language := NewLanguage(text); !language.IsZero() {
			languages = append(languages, language)
		}
	}
	return languages
}

func (l Language) String() string { return l.name }

func (l Language) IsZero() bool { return l.name == "" }

func (l Language) Covers(other Language) bool {
	if l.IsZero() || other.IsZero() {
		return false
	}
	return l == other || (l.name == typescript && other.name == javascript)
}
