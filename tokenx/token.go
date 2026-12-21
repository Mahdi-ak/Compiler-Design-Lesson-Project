package tokenx

import "fmt"

type TokenType string

const (
	ILLEGAL    TokenType = "ILLEGAL"
	EOF        TokenType = "EOF"
	ID         TokenType = "ID"
	INTEGER    TokenType = "Integer"
	REAL       TokenType = "Real"
	WHITESPACE TokenType = "WhiteSpace"

	KEYWORD_VAR    TokenType = "VAR"
	KEYWORD_FUNC   TokenType = "FUNC"
	KEYWORD_IF     TokenType = "IF"
	KEYWORD_ELSE   TokenType = "ELSE"
	KEYWORD_WHILE  TokenType = "WHILE"
	KEYWORD_RETURN TokenType = "RETURN"
	KEYWORD_PRINT  TokenType = "PRINT"
	KEYWORD_TRUE   TokenType = "TRUE"
	KEYWORD_FALSE  TokenType = "FALSE"

	STRING   TokenType = "STRING"
	ASSIGN   TokenType = "ASSIGN"
	PLUS     TokenType = "PLUS"
	MINUS    TokenType = "MINUS"
	ASTERISK TokenType = "ASTERISK"
	SLASH    TokenType = "SLASH"
	EQ       TokenType = "EQ"
	NOT_EQ   TokenType = "NOT_EQ"
	LT       TokenType = "LT"
	GT       TokenType = "GT"
	LTE      TokenType = "LTE"
	GTE      TokenType = "GTE"
	AND      TokenType = "AND"
	OR       TokenType = "OR"
	BANG     TokenType = "BANG"

	LPAREN    TokenType = "LPAREN"
	RPAREN    TokenType = "RPAREN"
	LBRACE    TokenType = "LBRACE"
	RBRACE    TokenType = "RBRACE"
	COMMA     TokenType = "COMMA"
	SEMICOLON TokenType = "SEMICOLON"
	COLON     TokenType = "COLON"
)

type Token struct {
	Type TokenType
	Lit  string
	Pos  int // zero-based rune offset into the source
	Line int // 1-based line
	Col  int // 1-based column, one per rune
}

// Diagnostic is a source error located at a 1-based line and column.
type Diagnostic struct {
	Line int
	Col  int
	Msg  string
}

func (d Diagnostic) Error() string {
	return fmt.Sprintf("%d:%d: %s", d.Line, d.Col, d.Msg)
}
