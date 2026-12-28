package coverage

import "path/filepath"

var languageOfExtension = map[string]string{
	".go":    "go",
	".java":  "java",
	".kt":    "java",
	".py":    "python",
	".ts":    typescript,
	".tsx":   typescript,
	".mts":   typescript,
	".cts":   typescript,
	".js":    javascript,
	".jsx":   javascript,
	".mjs":   javascript,
	".cjs":   javascript,
	".rs":    "rust",
	".rb":    "ruby",
	".cpp":   "cpp",
	".cc":    "cpp",
	".c":     "c",
	".h":     "c",
	".cs":    "csharp",
	".swift": "swift",
}

func LanguageOfFile(path string) Language {
	return NewLanguage(languageOfExtension[filepath.Ext(path)])
}
