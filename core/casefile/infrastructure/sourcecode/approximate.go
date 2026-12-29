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
		skipped:      regexp.MustCompile(`^import\b|^[|&]\s|^((export|declare)\s+)*type\s+\w+(<.*>)?\s*=|^export\s+(\*|\{[^}]*\})\s+from\b|^((export|default|declare|abstract)\s+)*class\b`),
		statement:    regexp.MustCompile(`^import\b|^((export|declare)\s+)*type\s+\w+(<.*>)?\s*=|^export\s+(\*|\{[^}]*\})\s+from\b`),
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
	}
)

func approximateExecutableLines(rules profile, content []byte) map[int]bool {
	source := strings.Split(string(content), "\n")
	candidates := make(map[int]bool)
	definesFunction := false
	inBlockComment := false
	inTripleQuote := ""
	skipDepth := 0
	previous := ""
	for index, raw := range source {
		line := strings.TrimSpace(raw)
		if skipDepth > 0 {
			skipDepth += openBrackets(line)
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
		if rules.typeBlock != nil && rules.typeBlock.MatchString(line) {
			skipDepth = strings.Count(line, "{") - strings.Count(line, "}")
			continue
		}
		if line == "{" && rules.signature != nil && rules.signature.MatchString(previous) {
			definesFunction = true
		}
		if rules.skipped.MatchString(line) {
			if rules.statement != nil && rules.statement.MatchString(line) {
				skipDepth = max(openBrackets(line), 0)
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
	if !definesFunction {
		return nil
	}
	return candidates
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

func openBrackets(line string) int {
	return strings.Count(line, "{") + strings.Count(line, "(") + strings.Count(line, "[") -
		strings.Count(line, "}") - strings.Count(line, ")") - strings.Count(line, "]")
}
