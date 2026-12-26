package lcov

import "path/filepath"

var extensionToLanguage = map[string]string{
	".go":    "go",
	".java":  "java",
	".kt":    "java",
	".py":    "python",
	".ts":    "typescript",
	".tsx":   "typescript",
	".mts":   "typescript",
	".cts":   "typescript",
	".js":    "javascript",
	".jsx":   "javascript",
	".mjs":   "javascript",
	".cjs":   "javascript",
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
