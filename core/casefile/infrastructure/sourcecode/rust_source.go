package sourcecode

import (
	"strings"
)

const (
	innerAttributeOpening = 3
	pathAttributeTokens   = 3
)

type rustModuleDeclaration struct {
	name      string
	path      string
	inline    []string
	underTest bool
}

type rustSource struct {
	testLines map[int]bool
	wholeFile bool
	lineCount int
	modules   []rustModuleDeclaration
	comments  map[int]int
}

func analyseRust(content string) (rustSource, bool) {
	tokens, comments, ok := tokenizeRust(content)
	if !ok {
		return rustSource{}, false
	}
	closes, opens, balanced := matchBrackets(tokens)
	if !balanced {
		return rustSource{}, false
	}
	scan := rustScan{tokens: tokens, closes: closes, opens: opens}
	source := rustSource{testLines: make(map[int]bool), lineCount: countLines(content), comments: comments}
	scan.run(&source)
	return source, true
}

func countLines(content string) int {
	count := strings.Count(content, "\n")
	if content != "" && !strings.HasSuffix(content, "\n") {
		count++
	}
	return count
}

func matchBrackets(tokens []rustToken) (map[int]int, map[int]int, bool) {
	partner := map[string]string{")": "(", "]": "[", "}": "{"}
	closes := make(map[int]int)
	opens := make(map[int]int)
	var stack []int
	for index, token := range tokens {
		if token.kind != rustPunct {
			continue
		}
		switch token.text {
		case "(", "[", "{":
			stack = append(stack, index)
		case ")", "]", "}":
			if len(stack) == 0 || tokens[stack[len(stack)-1]].text != partner[token.text] {
				return nil, nil, false
			}
			open := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			closes[open] = index
			opens[index] = open
		}
	}
	return closes, opens, len(stack) == 0
}

type rustScan struct {
	tokens []rustToken
	closes map[int]int
	opens  map[int]int
}

type rustAttribute struct {
	end  int
	test bool
	path string
}

func (s rustScan) isOuterAttributeAt(index int) bool {
	return index+1 < len(s.tokens) && s.tokens[index].isPunct("#") && s.tokens[index+1].isPunct("[")
}

func (s rustScan) attributeAt(index int) rustAttribute {
	open := index + 1
	end := s.closes[open]
	return rustAttribute{end: end, test: s.impliesTestAttribute(open+1, end), path: s.pathOf(open+1, end)}
}

func (s rustScan) run(source *rustSource) {
	s.markInnerCfgTest(source)
	testUntil := -1
	lastGroupEnd := -1
	lastGroupPath := ""
	var inline []string
	inTest := make([]bool, len(s.tokens))
	defer func() { s.leaveSharedLinesToProduction(source, inTest) }()
	for index := 0; index < len(s.tokens); {
		token := s.tokens[index]
		switch {
		case s.isOuterAttributeAt(index):
			first := index
			isTest := false
			path := ""
			for s.isOuterAttributeAt(index) {
				attribute := s.attributeAt(index)
				isTest = isTest || attribute.test
				if attribute.path != "" {
					path = attribute.path
				}
				index = attribute.end + 1
			}
			lastGroupEnd, lastGroupPath = index-1, path
			if isTest {
				if end, found := s.itemEnd(index); found {
					for line := s.tokens[first].line; line <= s.tokens[end].endLine; line++ {
						source.testLines[line] = true
					}
					testUntil = max(testUntil, end)
					for covered := first; covered <= end; covered++ {
						inTest[covered] = true
					}
				}
			}
			continue
		case token.isPunct("{"):
			name := ""
			if index >= 2 && s.tokens[index-2].isIdent("mod") && s.tokens[index-1].kind == rustIdent {
				name = s.tokens[index-1].text
			}
			inline = append(inline, name)
		case token.isPunct("}"):
			inline = inline[:len(inline)-1]
		case token.isIdent("mod") && index+2 < len(s.tokens) && s.tokens[index+1].kind == rustIdent && s.tokens[index+2].isPunct(";"):
			declaration := rustModuleDeclaration{name: s.tokens[index+1].text, inline: namesOf(inline), underTest: index <= testUntil}
			if s.startOfItemWithVisibility(index) == lastGroupEnd+1 {
				declaration.path = lastGroupPath
			}
			source.modules = append(source.modules, declaration)
		}
		index++
	}
}

func (s rustScan) leaveSharedLinesToProduction(source *rustSource, inTest []bool) {
	for index, token := range s.tokens {
		if inTest[index] {
			continue
		}
		for line := token.line; line <= token.endLine; line++ {
			delete(source.testLines, line)
		}
	}
}

func namesOf(stack []string) []string {
	var names []string
	for _, name := range stack {
		if name != "" {
			names = append(names, name)
		}
	}
	return names
}

func (s rustScan) startOfItemWithVisibility(modIndex int) int {
	start := modIndex
	if start > 0 && s.tokens[start-1].isPunct(")") {
		if open := s.opens[start-1]; open > 0 && s.tokens[open-1].isIdent("pub") {
			return open - 1
		}
	}
	if start > 0 && s.tokens[start-1].isIdent("pub") {
		return start - 1
	}
	return start
}

func (s rustScan) markInnerCfgTest(source *rustSource) {
	for index := 0; index+2 < len(s.tokens) && s.tokens[index].isPunct("#") && s.tokens[index+1].isPunct("!") && s.tokens[index+2].isPunct("["); {
		end := s.closes[index+2]
		if s.impliesTestAttribute(index+innerAttributeOpening, end) {
			source.wholeFile = true
		}
		index = end + 1
	}
}

func (s rustScan) impliesTestAttribute(from, to int) bool {
	if to-from >= 3 && s.tokens[from].isIdent("cfg") && s.tokens[from+1].isPunct("(") && s.closes[from+1] == to-1 {
		return s.impliesTest(from+2, to-1)
	}
	return s.isTestPath(from, to)
}

func (s rustScan) isTestPath(from, until int) bool {
	index := from
	last := ""
	for {
		if index >= until || s.tokens[index].kind != rustIdent {
			return false
		}
		last = s.tokens[index].text
		index++
		if index+1 < until && s.tokens[index].isPunct(":") && s.tokens[index+1].isPunct(":") {
			index += 2
			continue
		}
		break
	}
	endsPath := index == until || s.tokens[index].isPunct("(") || s.tokens[index].isPunct("=")
	return last == "test" && endsPath
}

func (s rustScan) pathOf(from, to int) string {
	if to-from != pathAttributeTokens || !s.tokens[from].isIdent("path") || !s.tokens[from+1].isPunct("=") || s.tokens[from+2].kind != rustLiteral {
		return ""
	}
	text := s.tokens[from+2].text
	if len(text) < 2 || !strings.HasPrefix(text, "\"") || !strings.HasSuffix(text, "\"") {
		return ""
	}
	return text[1 : len(text)-1]
}

func (s rustScan) impliesTest(from, until int) bool {
	if until-from == 1 {
		return s.tokens[from].isIdent("test")
	}
	if until-from < 3 || s.tokens[from].kind != rustIdent || !s.tokens[from+1].isPunct("(") || s.closes[from+1] != until-1 {
		return false
	}
	arguments := s.argumentsOf(from+2, until-1)
	switch s.tokens[from].text {
	case "all":
		for _, argument := range arguments {
			if s.impliesTest(argument[0], argument[1]) {
				return true
			}
		}
	case "any":
		for _, argument := range arguments {
			if !s.impliesTest(argument[0], argument[1]) {
				return false
			}
		}
		return len(arguments) > 0
	}
	return false
}

func (s rustScan) argumentsOf(from, to int) [][2]int {
	var arguments [][2]int
	start := from
	for index := from; index <= to; index++ {
		if index == to || s.tokens[index].isPunct(",") {
			if index > start {
				arguments = append(arguments, [2]int{start, index})
			}
			start = index + 1
			continue
		}
		if closing, opens := s.closes[index]; opens {
			index = closing
		}
	}
	return arguments
}
