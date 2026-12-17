package qasm

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

type token struct {
	Position
	text string
	kind byte
}
type lexer struct {
	src, file        string
	pos, line, start int
	tok              token
}

func fail(at Position, format string, args ...any) {
	panic(&Error{Position: at, Message: fmt.Sprintf(format, args...)})
}
func wrongWire(at Position, format string, args ...any) {
	panic(&Error{Position: at, Message: fmt.Sprintf(format, args...), Register: true})
}
func digit(c byte) bool { return '0' <= c && c <= '9' }
func (l *lexer) advance(n int) {
	for ; n > 0; n-- {
		if l.src[l.pos] == '\n' {
			l.line++
			l.start = l.pos + 1
		}
		l.pos++
	}
}
func (l *lexer) location() Position { return Position{l.file, l.line, l.pos - l.start + 1} }
func (l *lexer) next() token {
	prev := l.tok
	for l.pos < len(l.src) {
		s := l.src[l.pos:]
		switch {
		case strings.ContainsRune(" \r\n\t\f", rune(s[0])):
			l.advance(1)
		case strings.HasPrefix(s, "//"):
			n := strings.IndexByte(s, '\n')
			if n < 0 {
				n = len(s)
			}
			l.advance(n)
		case strings.HasPrefix(s, "/*"):
			n := strings.Index(s[2:], "*/")
			if n < 0 {
				fail(l.location(), "unfinished block comment")
			}
			l.advance(n + 4)
		default:
			goto ready
		}
	}
ready:
	s := l.src[l.pos:]
	l.tok = token{Position: l.location()}
	if len(s) == 0 {
		return prev
	}
	n := 1
	switch {
	case s[0] == '"':
		end := strings.IndexAny(s[1:], "\"\n\r\x00")
		if end < 0 || s[end+1] != '"' || end == 0 {
			fail(l.location(), "invalid include name")
		}
		n = end + 2
		l.tok.kind = 's'
	case len(s) >= 2 && s[0] == '0' && strings.ContainsRune("bBoOxX", rune(s[1])):
		n = 2
		for n < len(s) && strings.ContainsRune("0123456789abcdefABCDEF_", rune(s[n])) {
			n++
		}
		l.tok.kind = 'n'
	case digit(s[0]) || s[0] == '.':
		n = 0
		for n < len(s) && digit(s[n]) {
			n++
		}
		if n < len(s) && s[n] == '.' {
			n++
			for n < len(s) && digit(s[n]) {
				n++
			}
		}
		if n < len(s) && (s[n] == 'e' || s[n] == 'E') {
			n++
			if n < len(s) && (s[n] == '+' || s[n] == '-') {
				n++
			}
			for n < len(s) && digit(s[n]) {
				n++
			}
		}
		l.tok.kind = 'n'
	case strings.ContainsRune("+-*/^(){}[],;=@!<>", rune(s[0])):
		if len(s) > 1 {
			switch s[:2] {
			case "->", "==", "!=", "**", "<=", ">=":
				n = 2
			}
		}
		l.tok.kind = 'p'
	default:
		n = 0
		for n < len(s) {
			r, size := utf8.DecodeRuneInString(s[n:])
			if r != '_' && !unicode.IsLetter(r) && !(n != 0 && unicode.IsDigit(r)) {
				break
			}
			n += size
		}
		if n == 0 {
			fail(l.location(), "unexpected character %q", s[0])
		}
		l.tok.kind = 'i'
	}
	if n > 4096 {
		fail(l.location(), "token too long")
	}
	l.tok.text = s[:n]
	l.advance(n)
	return prev
}
func (l *lexer) take(s string) bool {
	if l.tok.text == s {
		l.next()
		return true
	}
	return false
}
func (l *lexer) expect(s string) {
	if !l.take(s) {
		fail(l.tok.Position, "expected %q, got %.64q", s, l.tok.text)
	}
}
func (l *lexer) id() token {
	if l.tok.kind != 'i' {
		fail(l.tok.Position, "expected identifier, got %.64q", l.tok.text)
	}
	return l.next()
}
