package sourcecode

import (
	"regexp"
	"sort"
	"strings"
)

type profile struct {
	lineComment  []string
	blockComment bool
	tripleQuoted bool
	skipped      *regexp.Regexp
	statements   []*regexp.Regexp
	typeBlock    *regexp.Regexp
	function     *regexp.Regexp
	signature    *regexp.Regexp
	starComment  bool
}

var (
	javaProfile = profile{
		lineComment:  []string{"//"},
		blockComment: true,
		skipped:      regexp.MustCompile(`^(package|import)\b|^((public|protected|private|abstract|final|static|sealed)\s+)*(class|enum|record)\b|^@\w+(\(.*\))?$`),
		typeBlock:    regexp.MustCompile(`^((public|protected|private|abstract|static)\s+)*@?interface\b`),
		function:     regexp.MustCompile(`^[\w<>\[\],.?\s@]*\w+\s*\([^;]*\)\s*(throws\s+[\w.,\s]+)?\{$|\bfun\s`),
		signature:    regexp.MustCompile(`^[\w<>\[\],.?\s@]*\w+\s*\([^;]*\)\s*(throws\s+[\w.,\s]+)?$`),
		starComment:  true,
	}
	pythonProfile = profile{
		lineComment:  []string{"#"},
		tripleQuoted: true,
		statements:   pythonImports,
		function:     regexp.MustCompile(`^(async\s+)?def\s`),
	}
	scriptProfile = profile{
		lineComment:  []string{"//"},
		blockComment: true,
		skipped:      regexp.MustCompile(`^((export|default|declare|abstract)\s+)*class\b`),
		statements:   scriptStatements,
		typeBlock:    regexp.MustCompile(`^((export|declare)\s+)*(interface|enum|type\s+\w+\s*=\s*\{)`),
		function:     regexp.MustCompile(`\bfunction\b|=>|^(async\s+|static\s+|public\s+|private\s+|protected\s+)*\w+\s*\([^)]*\)\s*(:\s*[\w<>\[\]|. ]+)?\s*\{$`),
		signature:    regexp.MustCompile(`^(async\s+|static\s+|public\s+|private\s+|protected\s+)*\w+\s*\([^)]*\)\s*(:\s*[\w<>\[\]|. ]+)?\s*$`),
		starComment:  true,
	}
	rustProfile = profile{
		lineComment:  []string{"//"},
		blockComment: true,
		skipped:      regexp.MustCompile(`^#!?\[|^(pub(\([^)]*\))?\s+)?(mod|impl)\b`),
		statements:   rustImports,
		typeBlock:    regexp.MustCompile(`^(pub(\([^)]*\))?\s+)?(struct|enum|trait|union)\b`),
		function:     regexp.MustCompile(`\bfn\s`),
	}
)

const (
	name         = `[\w$]+`
	renamed      = `(?:type\s+)?` + name + `(?:\s+as\s+` + name + `)?`
	braces       = `\{(?:\s*` + renamed + `\s*,?)*\s*\}`
	scriptString = `(?:"[^"'\\\n]*"|'[^"'\\\n]*')`
	endOfLine    = `[ \t]*\r?$`
	rustSegment  = `\w+`
	rustItem     = `(?:` + rustSegment + `::)*(?:\*|` + rustSegment + `(?:\s+as\s+\w+)?)`
	rustFlat     = `\{\s*(?:` + rustItem + `\s*,\s*)*(?:` + rustItem + `)?\s*\}`
	rustNested   = `\{\s*(?:(?:` + rustItem + `|(?:` + rustSegment + `::)*` + rustFlat + `)\s*,\s*)*(?:` + rustItem + `|(?:` + rustSegment + `::)*` + rustFlat + `)?\s*\}`
)

var (
	scriptStatements = []*regexp.Regexp{
		regexp.MustCompile(`(?m)^[ \t]*(?:import|export)\s+(?:type\s+)?(?:\*(?:\s+as\s+` + name + `)?|` + name + `(?:\s*,\s*(?:\*\s+as\s+` + name + `|` + braces + `))?|` + braces + `)\s*from\s*` + scriptString + `[ \t]*;?` + endOfLine),
		regexp.MustCompile(`(?m)^[ \t]*import\s*` + scriptString + `[ \t]*;?` + endOfLine),
		regexp.MustCompile(`(?m)^[ \t]*(?:(?:export|declare)\s+)*type\s+\w+(?:<[\w \t,.=|]*>)?[ \t]*=[ \t]*(?:[\w \t.|&<>\[\],?:]|"[^"\n()\[\]{}]*"|'[^'\n()\[\]{}]*')*[\w\]>"']` + `;?` + endOfLine),
	}
	pythonImports = []*regexp.Regexp{
		regexp.MustCompile(`(?m)^[ \t]*from[ \t]+[\w.]+[ \t]+import[ \t]+(?:\*|\(\s*(?:\w+(?:\s+as\s+\w+)?\s*,?\s*)*\)|\w+(?:[ \t]+as[ \t]+\w+)?(?:[ \t]*,[ \t]*\w+(?:[ \t]+as[ \t]+\w+)?)*)` + endOfLine),
		regexp.MustCompile(`(?m)^[ \t]*import[ \t]+[\w.]+(?:[ \t]+as[ \t]+\w+)?(?:[ \t]*,[ \t]*[\w.]+(?:[ \t]+as[ \t]+\w+)?)*` + endOfLine),
	}
	rustImports = []*regexp.Regexp{
		regexp.MustCompile(`(?m)^[ \t]*(?:pub(?:\([^)\n]*\))?\s+)?use\s+(?:::)?(?:` + rustSegment + `::)*(?:\*|` + rustSegment + `(?:\s+as\s+\w+)?|` + rustFlat + `|` + rustNested + `)\s*;` + endOfLine),
		regexp.MustCompile(`(?m)^[ \t]*extern\s+crate\s+\w+(?:\s+as\s+\w+)?\s*;` + endOfLine),
	}
)

func linesOfStatements(rules profile, content string) map[int]bool {
	if len(rules.statements) == 0 {
		return nil
	}
	var newlines []int
	for index, char := range content {
		if char == '\n' {
			newlines = append(newlines, index)
		}
	}
	lineAt := func(offset int) int { return sort.SearchInts(newlines, offset) + 1 }
	covered := make(map[int]bool)
	for _, statement := range rules.statements {
		for _, match := range statement.FindAllStringIndex(content, -1) {
			for line := lineAt(match[0]); line <= lineAt(match[1]-1); line++ {
				covered[line] = true
			}
		}
	}
	return covered
}

func approximateExecutableLines(rules profile, content []byte) map[int]bool {
	source := strings.Split(string(content), "\n")
	statements := linesOfStatements(rules, string(content))
	candidates, open := scanLines(rules, source, statements)
	if open {
		rules.typeBlock = nil
		candidates, _ = scanLines(rules, source, statements)
	}
	return candidates
}

func scanLines(rules profile, source []string, statements map[int]bool) (map[int]bool, bool) {
	candidates := make(map[int]bool)
	definesFunction := false
	inBlockComment := false
	inTripleQuote := ""
	skipDepth := 0
	previous := ""
	for index, raw := range source {
		line := strings.TrimSpace(raw)
		if skipDepth > 0 {
			skipDepth += strings.Count(line, "{") - strings.Count(line, "}")
			continue
		}
		if inBlockComment {
			inBlockComment = !strings.Contains(line, "*/")
			continue
		}
		if inTripleQuote != "" {
			if strings.Contains(line, inTripleQuote) {
				inTripleQuote = ""
			}
			continue
		}
		if statements[index+1] {
			continue
		}
		if line == "" || startsComment(rules, line) {
			continue
		}
		if rules.blockComment && strings.HasPrefix(line, "/*") {
			inBlockComment = !strings.Contains(line, "*/")
			continue
		}
		if rules.tripleQuoted {
			if quote := tripleQuoteOf(line); quote != "" {
				if strings.Count(line, quote) == 1 {
					inTripleQuote = quote
				}
				continue
			}
		}
		if rules.typeBlock != nil && rules.typeBlock.MatchString(line) {
			skipDepth = strings.Count(line, "{") - strings.Count(line, "}")
			continue
		}
		if line == "{" && rules.signature != nil && rules.signature.MatchString(previous) {
			definesFunction = true
		}
		if (rules.skipped != nil && rules.skipped.MatchString(line)) || isOnlyPunctuation(line) {
			continue
		}
		if rules.function.MatchString(line) {
			definesFunction = true
		}
		previous = line
		candidates[index+1] = true
	}
	if skipDepth > 0 {
		return nil, true
	}
	if !definesFunction {
		return nil, false
	}
	return candidates, false
}

func startsComment(rules profile, line string) bool {
	for _, prefix := range rules.lineComment {
		if strings.HasPrefix(line, prefix) {
			return true
		}
	}
	return rules.starComment && strings.HasPrefix(line, "*")
}

func tripleQuoteOf(line string) string {
	for _, quote := range []string{`"""`, `'''`} {
		if strings.HasPrefix(line, quote) {
			return quote
		}
	}
	return ""
}

func isOnlyPunctuation(line string) bool {
	return strings.Trim(line, "{}()[];,") == ""
}
