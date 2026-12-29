package sourcecode

import (
	"regexp"
	"strings"
)

type profile struct {
	lineComment  []string
	blockComment bool
	tripleQuoted bool
	skipped      *regexp.Regexp
	statement    *regexp.Regexp
	typeBlock    *regexp.Regexp
	function     *regexp.Regexp
	signature    *regexp.Regexp
	starComment  bool

	apostropheIsCharacter bool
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
		skipped:      regexp.MustCompile(`^(import|from)\s|^type\s+\w+(\[.*\])?\s*=|^\w+\s*:\s*TypeAlias\b`),
		statement:    regexp.MustCompile(`^(import|from)\s|^type\s+\w+(\[.*\])?\s*=`),
		function:     regexp.MustCompile(`^(async\s+)?def\s`),
	}
	scriptProfile = profile{
		lineComment:  []string{"//"},
		blockComment: true,
		skipped:      regexp.MustCompile(`^import\s+["'{*\w$]|^[|&]\s|^((export|declare)\s+)*type\s+\w+(<.*>)?\s*=|^export\s+(\*|\{[^}]*\})\s+from\b|^((export|default|declare|abstract)\s+)*class\b`),
		statement:    regexp.MustCompile(`^import\s+["'{*\w$]|^((export|declare)\s+)*type\s+\w+(<.*>)?\s*=|^export\s+(\*|\{[^}]*\})\s+from\b`),
		typeBlock:    regexp.MustCompile(`^((export|declare)\s+)*(interface|enum|type\s+\w+\s*=\s*\{)`),
		function:     regexp.MustCompile(`\bfunction\b|=>|^(async\s+|static\s+|public\s+|private\s+|protected\s+)*\w+\s*\([^)]*\)\s*(:\s*[\w<>\[\]|. ]+)?\s*\{$`),
		signature:    regexp.MustCompile(`^(async\s+|static\s+|public\s+|private\s+|protected\s+)*\w+\s*\([^)]*\)\s*(:\s*[\w<>\[\]|. ]+)?\s*$`),
		starComment:  true,
	}
	rustProfile = profile{
		lineComment:  []string{"//"},
		blockComment: true,
		skipped:      regexp.MustCompile(`^(use|extern\s+crate)\b|^#!?\[|^(pub(\([^)]*\))?\s+)?(mod|impl|use|type)\b`),
		statement:    regexp.MustCompile(`^(pub(\([^)]*\))?\s+)?(use|type)\b|^extern\s+crate\b`),
		typeBlock:    regexp.MustCompile(`^(pub(\([^)]*\))?\s+)?(struct|enum|trait|union)\b`),
		function:     regexp.MustCompile(`\bfn\s`),

		apostropheIsCharacter: true,
	}
)

func approximateExecutableLines(rules profile, content []byte) map[int]bool {
	source := strings.Split(string(content), "\n")
	notSkipped := make(map[int]bool)
	for {
		candidates, unclosed := scanSource(rules, source, notSkipped)
		if unclosed < 0 {
			return candidates
		}
		notSkipped[unclosed] = true
	}
}

func scanSource(rules profile, source []string, notSkipped map[int]bool) (map[int]bool, int) {
	candidates := make(map[int]bool)
	definesFunction := false
	inBlockComment := false
	inTripleQuote := ""
	typeDepth, statementDepth := 0, 0
	openAt := -1
	previous := ""
	for index, raw := range source {
		line := strings.TrimSpace(raw)
		if typeDepth > 0 {
			typeDepth += bracketsOpenedBy(rules, line, true)
			if typeDepth <= 0 {
				typeDepth, openAt = 0, -1
			}
			continue
		}
		if statementDepth > 0 {
			statementDepth += bracketsOpenedBy(rules, line, false)
			if statementDepth <= 0 {
				statementDepth, openAt = 0, -1
			}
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
		if rules.typeBlock != nil && rules.typeBlock.MatchString(line) && !notSkipped[index] {
			typeDepth = max(bracketsOpenedBy(rules, line, true), 0)
			if typeDepth > 0 {
				openAt = index
			}
			continue
		}
		if line == "{" && rules.signature != nil && rules.signature.MatchString(previous) {
			definesFunction = true
		}
		if rules.skipped.MatchString(line) && !notSkipped[index] {
			if rules.statement != nil && rules.statement.MatchString(line) {
				statementDepth = max(bracketsOpenedBy(rules, line, false), 0)
				if statementDepth > 0 {
					openAt = index
				}
			}
			continue
		}
		if isOnlyPunctuation(line) {
			continue
		}
		if rules.function.MatchString(line) {
			definesFunction = true
		}
		previous = line
		candidates[index+1] = true
	}
	if openAt >= 0 {
		return nil, openAt
	}
	if !definesFunction {
		return nil, -1
	}
	return candidates, -1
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

func bracketsOpenedBy(rules profile, line string, bracesOnly bool) int {
	opened := 0
	text := []rune(line)
	for index := 0; index < len(text); index++ {
		switch char := text[index]; {
		case char == '"' || char == '`' || (char == '\'' && !rules.apostropheIsCharacter):
			index = endOfString(text, index)
		case char == '\'':
			index = endOfCharacter(text, index)
		case startsCommentAt(rules, text, index):
			return opened
		case char == '{':
			opened++
		case char == '}':
			opened--
		case !bracesOnly && (char == '(' || char == '['):
			opened++
		case !bracesOnly && (char == ')' || char == ']'):
			opened--
		}
	}
	return opened
}

func endOfString(text []rune, start int) int {
	quote := text[start]
	for index := start + 1; index < len(text); index++ {
		switch text[index] {
		case '\\':
			index++
		case quote:
			return index
		}
	}
	return len(text)
}

func endOfCharacter(text []rune, start int) int {
	if start+2 < len(text) && text[start+1] != '\\' && text[start+2] == '\'' {
		return start + 2
	}
	if start+3 < len(text) && text[start+1] == '\\' && text[start+3] == '\'' {
		return start + 3
	}
	return start
}

func startsCommentAt(rules profile, text []rune, index int) bool {
	rest := string(text[index:])
	for _, prefix := range rules.lineComment {
		if strings.HasPrefix(rest, prefix) {
			return true
		}
	}
	return rules.blockComment && strings.HasPrefix(rest, "/*")
}
