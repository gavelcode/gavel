package lcov

import "path/filepath"

const fallbackLanguage = "other"

var extensionToLanguage = map[string]string{
	".go":    "go",
	".java":  "java",
	".kt":    "java",
	".py":    "python",
	".ts":    "typescript",
	".tsx":   "typescript",
	".js":    "javascript",
	".jsx":   "javascript",
	".rs":    "rust",
	".rb":    "ruby",
	".cpp":   "cpp",
	".cc":    "cpp",
	".c":     "c",
	".h":     "c",
	".cs":    "csharp",
	".swift": "swift",
}

func LanguageOf(path string) (string, bool) {
	lang, ok := extensionToLanguage[filepath.Ext(path)]
	return lang, ok
}

func languageFromPath(path string) string {
	if lang, ok := LanguageOf(path); ok {
		return lang
	}
	return fallbackLanguage
}
