package lexer

import (
	"compiler/tokenx"
	"fmt"
	"strings"
	"unicode"
)

// Lexer turns source text into tokens. It tracks a 1-based line and column
// alongside the zero-based rune offset of every token.
type Lexer struct {
	input    []rune
	position int // index of the next rune
	start    int // index where the current token starts

	line int // 1-based line of the next rune
	col  int // 1-based column of the next rune

	startLine int
	startCol  int

	prevCR bool // previous rune was \r, so \r\n counts as one line break

	errors []tokenx.Diagnostic
}

var keywords = map[string]tokenx.TokenType{
	"var":    tokenx.KEYWORD_VAR,
	"func":   tokenx.KEYWORD_FUNC,
	"if":     tokenx.KEYWORD_IF,
	"else":   tokenx.KEYWORD_ELSE,
	"while":  tokenx.KEYWORD_WHILE,
	"return": tokenx.KEYWORD_RETURN,
	"print":  tokenx.KEYWORD_PRINT,
	"true":   tokenx.KEYWORD_TRUE,
	"false":  tokenx.KEYWORD_FALSE,
}

func New(input string) *Lexer {
	return &Lexer{input: []rune(input), line: 1, col: 1}
}

func (l *Lexer) peek() rune {
	if l.position >= len(l.input) {
		return 0
	}
	return l.input[l.position]
}

// advance consumes one rune and updates the line/column counters.
func (l *Lexer) advance() rune {
	if l.position >= len(l.input) {
		return 0
	}
	ch := l.input[l.position]
	l.position++
	switch ch {
	case '\r':
		l.line++
		l.col = 1
	case '\n':
		if !l.prevCR {
			l.line++
			l.col = 1
		}
	default:
		l.col++
	}
	l.prevCR = ch == '\r'
	return ch
}

func (l *Lexer) errorf(format string, args ...any) {
	l.errors = append(l.errors, tokenx.Diagnostic{
		Line: l.startLine,
		Col:  l.startCol,
		Msg:  fmt.Sprintf(format, args...),
	})
}

// Errors returns the lexical diagnostics produced so far.
func (l *Lexer) Errors() []tokenx.Diagnostic {
	return l.errors
}

func (l *Lexer) eof() bool {
	return l.position >= len(l.input)
}

func (l *Lexer) emit(t tokenx.TokenType) tokenx.Token {
	lit := string(l.input[l.start:l.position])
	tok := tokenx.Token{
		Type: t,
		Lit:  lit,
		Pos:  l.start,
		Line: l.startLine,
		Col:  l.startCol,
	}
	l.start = l.position
	return tok
}

// skipTrivia consumes whitespace and // comments up to a newline or EOF.
func (l *Lexer) skipTrivia() {
	for !l.eof() {
		if unicode.IsSpace(l.peek()) {
			l.advance()
			continue
		}
		if l.peek() == '/' && l.position+1 < len(l.input) && l.input[l.position+1] == '/' {
			for !l.eof() && l.peek() != '\n' {
				l.advance()
			}
			continue
		}
		break
	}
}

// scanString consumes a string literal, keeping the raw lexeme. Only
// \", \\, \n and \t are valid escapes; the lexer reports anything else.
func (l *Lexer) scanString() tokenx.Token {
	l.advance() // opening quote
	for !l.eof() {
		switch l.peek() {
		case '"':
			l.advance()
			return l.emit(tokenx.STRING)
		case '\\':
			l.advance()
			if l.eof() {
				break
			}
			esc := l.peek()
			if !strings.ContainsRune("\"\\nt", esc) {
				l.errorf("unknown escape sequence \\%c", esc)
			}
			l.advance()
		default:
			l.advance()
		}
	}
	l.errorf("unterminated string")
	return l.emit(tokenx.ILLEGAL)
}

func lookupKeyword(word string) tokenx.TokenType {
	if tok, ok := keywords[word]; ok {
		return tok
	}
	return tokenx.ID
}

func (l *Lexer) NextToken() tokenx.Token {
	l.skipTrivia()

	if l.eof() {
		return tokenx.Token{Type: tokenx.EOF, Pos: l.position, Line: l.line, Col: l.col}
	}

	l.start = l.position
	l.startLine = l.line
	l.startCol = l.col

	ch := l.peek()

	switch {
	case unicode.IsLetter(ch) || ch == '_':
		for unicode.IsLetter(l.peek()) || unicode.IsDigit(l.peek()) || l.peek() == '_' {
			l.advance()
		}
		literal := string(l.input[l.start:l.position])
		return l.emit(lookupKeyword(literal))

	case unicode.IsDigit(ch):
		for unicode.IsDigit(l.peek()) {
			l.advance()
		}
		if l.peek() == '.' && l.position+1 < len(l.input) && unicode.IsDigit(l.input[l.position+1]) {
			l.advance()
			for unicode.IsDigit(l.peek()) {
				l.advance()
			}
			return l.emit(tokenx.REAL)
		}
		return l.emit(tokenx.INTEGER)

	case ch == '"':
		return l.scanString()

	default:
		l.advance()

		switch ch {
		case '=':
			if l.peek() == '=' {
				l.advance()
				return l.emit(tokenx.EQ)
			}
			return l.emit(tokenx.ASSIGN)

		case '!':
			if l.peek() == '=' {
				l.advance()
				return l.emit(tokenx.NOT_EQ)
			}
			return l.emit(tokenx.BANG)

		case '<':
			if l.peek() == '=' {
				l.advance()
				return l.emit(tokenx.LTE)
			}
			return l.emit(tokenx.LT)

		case '>':
			if l.peek() == '=' {
				l.advance()
				return l.emit(tokenx.GTE)
			}
			return l.emit(tokenx.GT)

		case '&':
			if l.peek() == '&' {
				l.advance()
				return l.emit(tokenx.AND)
			}
			l.errorf("unexpected character %q", ch)
			return l.emit(tokenx.ILLEGAL)

		case '|':
			if l.peek() == '|' {
				l.advance()
				return l.emit(tokenx.OR)
			}
			l.errorf("unexpected character %q", ch)
			return l.emit(tokenx.ILLEGAL)

		case '+':
			return l.emit(tokenx.PLUS)
		case '-':
			return l.emit(tokenx.MINUS)
		case '*':
			return l.emit(tokenx.ASTERISK)
		case '/':
			return l.emit(tokenx.SLASH)

		case '(':
			return l.emit(tokenx.LPAREN)
		case ')':
			return l.emit(tokenx.RPAREN)
		case '{':
			return l.emit(tokenx.LBRACE)
		case '}':
			return l.emit(tokenx.RBRACE)
		case ',':
			return l.emit(tokenx.COMMA)
		case ';':
			return l.emit(tokenx.SEMICOLON)
		case ':':
			return l.emit(tokenx.COLON)

		default:
			l.errorf("unexpected character %q", ch)
			return l.emit(tokenx.ILLEGAL)
		}
	}
}
