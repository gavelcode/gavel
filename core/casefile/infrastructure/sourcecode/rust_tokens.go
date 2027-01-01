package sourcecode

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

type rustTokenKind int

const (
	rustIdent rustTokenKind = iota
	rustLiteral
	rustLifetime
	rustPunct
)

type rustToken struct {
	kind    rustTokenKind
	text    string
	line    int
	endLine int
}

func (t rustToken) is(kind rustTokenKind, text string) bool {
	return t.kind == kind && t.text == text
}

func (t rustToken) isPunct(text string) bool { return t.is(rustPunct, text) }

func (t rustToken) isIdent(text string) bool { return t.is(rustIdent, text) }

type rustLexer struct {
	source   string
	pos      int
	line     int
	tokens   []rustToken
	comments map[int]int
}

func tokenizeRust(source string) ([]rustToken, map[int]int, bool) {
	lexer := rustLexer{source: source, line: 1, comments: make(map[int]int)}
	lexer.skipShebang()
	for lexer.pos < len(lexer.source) {
		if !lexer.next() {
			return nil, nil, false
		}
	}
	return lexer.tokens, lexer.comments, true
}

func (l *rustLexer) skipShebang() {
	if strings.HasPrefix(l.source, "#!") && !strings.HasPrefix(l.source, "#![") {
		if end := strings.IndexByte(l.source, '\n'); end >= 0 {
			l.pos = end
		} else {
			l.pos = len(l.source)
		}
	}
}

func (l *rustLexer) at(offset int) byte {
	if l.pos+offset < len(l.source) {
		return l.source[l.pos+offset]
	}
	return 0
}

func (l *rustLexer) emit(kind rustTokenKind, start, startLine int) {
	l.tokens = append(l.tokens, rustToken{kind: kind, text: l.source[start:l.pos], line: startLine, endLine: l.line})
}

func (l *rustLexer) next() bool {
	char := l.source[l.pos]
	switch {
	case char == '\n':
		l.line++
		l.pos++
	case char == ' ' || char == '\t' || char == '\r':
		l.pos++
	case char == '/' && l.at(1) == '/':
		for l.pos < len(l.source) && l.source[l.pos] != '\n' {
			l.pos++
		}
	case char == '/' && l.at(1) == '*':
		return l.skipBlockComment()
	case char == '"':
		return l.lexString(l.pos)
	case char == '\'':
		return l.lexQuote(l.pos)
	case char >= '0' && char <= '9':
		l.lexNumber()
	default:
		current, _ := utf8.DecodeRuneInString(l.source[l.pos:])
		if isRustIdentStart(current) {
			return l.lexWord()
		}
		start := l.pos
		l.pos += utf8.RuneLen(current)
		if current == utf8.RuneError {
			l.pos = start + 1
		}
		l.emit(rustPunct, start, l.line)
	}
	return true
}

func (l *rustLexer) skipBlockComment() bool {
	depth := 0
	startLine := l.line
	for l.pos < len(l.source) {
		switch {
		case l.source[l.pos] == '/' && l.at(1) == '*':
			depth++
			l.pos += 2
		case l.source[l.pos] == '*' && l.at(1) == '/':
			depth--
			l.pos += 2
			if depth == 0 {
				if l.line > startLine {
					l.comments[startLine] = l.line
				}
				return true
			}
		default:
			if l.source[l.pos] == '\n' {
				l.line++
			}
			l.pos++
		}
	}
	return false
}

func (l *rustLexer) lexString(start int) bool {
	startLine := l.line
	l.pos++
	for l.pos < len(l.source) {
		switch l.source[l.pos] {
		case '\\':
			if l.at(1) == '\n' {
				l.line++
			}
			l.pos += 2
		case '\n':
			l.line++
			l.pos++
		case '"':
			l.pos++
			l.emit(rustLiteral, start, startLine)
			return true
		default:
			l.pos++
		}
	}
	return false
}

func (l *rustLexer) lexRawString(start int) bool {
	startLine := l.line
	hashes := 0
	for l.at(hashes) == '#' {
		hashes++
	}
	if l.at(hashes) != '"' {
		return false
	}
	closing := "\"" + strings.Repeat("#", hashes)
	l.pos += hashes + 1
	end := strings.Index(l.source[l.pos:], closing)
	if end < 0 {
		return false
	}
	l.line += strings.Count(l.source[l.pos:l.pos+end], "\n")
	l.pos += end + len(closing)
	l.emit(rustLiteral, start, startLine)
	return true
}

func (l *rustLexer) lexQuote(start int) bool {
	if l.at(1) == '\\' {
		l.pos += 3
		for l.pos < len(l.source) && l.source[l.pos] != '\'' {
			if l.source[l.pos] == '\n' {
				return false
			}
			l.pos++
		}
		if l.pos >= len(l.source) {
			return false
		}
		l.pos++
		l.emit(rustLiteral, start, l.line)
		return true
	}
	r, size := utf8.DecodeRuneInString(l.source[l.pos+1:])
	if r != utf8.RuneError && r != '\n' && l.at(1+size) == '\'' {
		l.pos += 2 + size
		l.emit(rustLiteral, start, l.line)
		return true
	}
	l.pos++
	for l.pos < len(l.source) {
		next, width := utf8.DecodeRuneInString(l.source[l.pos:])
		if !isRustIdentContinue(next) {
			break
		}
		l.pos += width
	}
	if l.pos == start+1 {
		l.emit(rustPunct, start, l.line)
		return true
	}
	l.emit(rustLifetime, start, l.line)
	return true
}

func (l *rustLexer) lexNumber() {
	start := l.pos
	for l.pos < len(l.source) {
		char := l.source[l.pos]
		isDigitOrLetter := char == '_' || (char >= '0' && char <= '9') || (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z')
		fraction := char == '.' && l.at(1) >= '0' && l.at(1) <= '9'
		if !isDigitOrLetter && !fraction {
			break
		}
		l.pos++
	}
	l.emit(rustLiteral, start, l.line)
}

func (l *rustLexer) lexWord() bool {
	start := l.pos
	for l.pos < len(l.source) {
		r, width := utf8.DecodeRuneInString(l.source[l.pos:])
		if !isRustIdentContinue(r) {
			break
		}
		l.pos += width
	}
	word := l.source[start:l.pos]
	switch word {
	case "r", "br", "cr":
		if l.at(0) == '"' || l.at(0) == '#' {
			if l.rawStringFollows() {
				return l.lexRawString(start)
			}
			if word == "r" && l.at(0) == '#' {
				return l.lexRawIdent(start)
			}
		}
	case "b", "c":
		if l.at(0) == '"' {
			return l.lexString(start)
		}
		if word == "b" && l.at(0) == '\'' {
			return l.lexQuote(start)
		}
	}
	l.emit(rustIdent, start, l.line)
	return true
}

func (l *rustLexer) rawStringFollows() bool {
	offset := 0
	for l.at(offset) == '#' {
		offset++
	}
	return l.at(offset) == '"'
}

func (l *rustLexer) lexRawIdent(start int) bool {
	l.pos++
	r, _ := utf8.DecodeRuneInString(l.source[l.pos:])
	if !isRustIdentStart(r) {
		return false
	}
	for l.pos < len(l.source) {
		next, width := utf8.DecodeRuneInString(l.source[l.pos:])
		if !isRustIdentContinue(next) {
			break
		}
		l.pos += width
	}
	l.emit(rustIdent, start, l.line)
	return true
}

func isRustIdentStart(r rune) bool { return r == '_' || unicode.IsLetter(r) }

func isRustIdentContinue(r rune) bool { return isRustIdentStart(r) || unicode.IsDigit(r) }
