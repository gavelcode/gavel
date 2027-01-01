package sourcecode

import (
	"unicode"
	"unicode/utf8"
)

const externKeyword = "extern"

func (s rustScan) itemEnd(from int) (int, bool) {
	index := s.afterQualifiers(from)
	if index >= len(s.tokens) {
		return 0, false
	}
	token := s.tokens[index]
	if token.kind == rustPunct && token.text == "{" {
		return s.blockEnd(index)
	}
	if token.kind == rustIdent {
		switch token.text {
		case "use", "static", "type", "let", "const", externKeyword:
			return s.untilSemicolon(index)
		case "mod", "fn", "impl", "struct", "enum", "trait", "union", "macro_rules":
			return s.untilBodyOrSemicolon(index)
		case "if", "match", "for", "while", "loop":
			return s.blockEnd(index)
		}
	}
	return s.untilEndOfMember(from, index)
}

func (s rustScan) afterQualifiers(from int) int {
	index := from
	for index < len(s.tokens) {
		token := s.tokens[index]
		if token.kind != rustIdent {
			return index
		}
		switch token.text {
		case "pub":
			index++
			if index < len(s.tokens) && s.tokens[index].isPunct("(") {
				index = s.closes[index] + 1
			}
		case "async", "unsafe", "default", "safe":
			index++
		case externKeyword:
			if index+1 < len(s.tokens) && s.tokens[index+1].isIdent("crate") {
				return index
			}
			index++
			if index < len(s.tokens) && s.tokens[index].kind == rustLiteral {
				index++
			}
		case "const":
			next := index + 1
			if next < len(s.tokens) && s.tokens[next].kind == rustIdent && isFunctionQualifier(s.tokens[next].text) {
				index++
				continue
			}
			return index
		default:
			return index
		}
	}
	return index
}

func isFunctionQualifier(word string) bool {
	switch word {
	case "fn", "async", "unsafe", externKeyword:
		return true
	}
	return false
}

func (s rustScan) untilSemicolon(from int) (int, bool) {
	for index := from; index < len(s.tokens); index++ {
		if closing, opens := s.closes[index]; opens {
			index = closing
			continue
		}
		if s.tokens[index].isPunct(";") {
			return index, true
		}
		if s.closesEnclosing(index) {
			return index - 1, index-1 >= from
		}
	}
	return 0, false
}

func (s rustScan) untilBodyOrSemicolon(from int) (int, bool) {
	for index := from; index < len(s.tokens); index++ {
		if s.tokens[index].isPunct("{") {
			return s.closes[index], true
		}
		if closing, opens := s.closes[index]; opens {
			index = closing
			continue
		}
		if s.tokens[index].isPunct(";") {
			return index, true
		}
		if s.closesEnclosing(index) {
			return 0, false
		}
	}
	return 0, false
}

func (s rustScan) blockEnd(from int) (int, bool) {
	index := from
	for {
		for index < len(s.tokens) && !s.tokens[index].isPunct("{") {
			if closing, opens := s.closes[index]; opens {
				index = closing + 1
				continue
			}
			if s.closesEnclosing(index) || s.tokens[index].isPunct(";") {
				return 0, false
			}
			index++
		}
		if index >= len(s.tokens) {
			return 0, false
		}
		end := s.closes[index]
		if end+1 < len(s.tokens) && s.tokens[end+1].isIdent("else") {
			index = end + 2
			continue
		}
		return end, true
	}
}

func (s rustScan) closesEnclosing(index int) bool {
	_, closes := s.opens[index]
	return closes
}

func (s rustScan) untilEndOfMember(first, from int) (int, bool) {
	angles := 0
	for index := from; index < len(s.tokens); index++ {
		token := s.tokens[index]
		if s.closesEnclosing(index) {
			return max(index-1, first), true
		}
		if token.kind != rustPunct {
			continue
		}
		switch token.text {
		case "<":
			if s.opensGenerics(index) {
				angles++
			}
		case ">":
			if index > 0 && s.tokens[index-1].isPunct("=") {
				angles = 0
				continue
			}
			arrow := index > 0 && (s.tokens[index-1].isPunct("-") || s.tokens[index-1].isPunct("="))
			if angles > 0 && !arrow {
				angles--
			}
		case ";":
			return index, true
		case ",":
			if angles == 0 {
				return index, true
			}
		case "{":
			end := s.closes[index]
			if s.isArmBody(index) || s.isMacroBody(index) {
				if s.isArmBody(index) && end+1 < len(s.tokens) && s.tokens[end+1].isPunct(",") {
					return end + 1, true
				}
				return end, true
			}
			index = end
		case "(", "[":
			index = s.closes[index]
		}
	}
	return 0, false
}

func (s rustScan) opensGenerics(angle int) bool {
	if angle == 0 {
		return false
	}
	previous := s.tokens[angle-1]
	if previous.isPunct(":") {
		return angle >= 2 && s.tokens[angle-2].isPunct(":")
	}
	if previous.kind != rustIdent {
		return false
	}
	first, _ := utf8.DecodeRuneInString(previous.text)
	return unicode.IsUpper(first)
}

func (s rustScan) isArmBody(brace int) bool {
	return brace >= 2 && s.tokens[brace-1].isPunct(">") && s.tokens[brace-2].isPunct("=")
}

func (s rustScan) isMacroBody(brace int) bool {
	return brace >= 1 && s.tokens[brace-1].isPunct("!")
}
