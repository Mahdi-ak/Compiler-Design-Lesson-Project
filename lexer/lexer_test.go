package lexer

import (
	"compiler/tokenx"
	"testing"
)

func collect(t *testing.T, src string) []tokenx.Token {
	t.Helper()
	l := New(src)
	var toks []tokenx.Token
	for {
		tok := l.NextToken()
		toks = append(toks, tok)
		if tok.Type == tokenx.EOF {
			return toks
		}
	}
}

func checkToken(t *testing.T, tok tokenx.Token, typ tokenx.TokenType, lit string, pos, line, col int) {
	t.Helper()
	if tok.Type != typ || tok.Lit != lit || tok.Pos != pos || tok.Line != line || tok.Col != col {
		t.Fatalf("got %s %q pos=%d line=%d col=%d, want %s %q pos=%d line=%d col=%d",
			tok.Type, tok.Lit, tok.Pos, tok.Line, tok.Col, typ, lit, pos, line, col)
	}
}

func TestEmptyInput(t *testing.T) {
	toks := collect(t, "")
	if len(toks) != 1 {
		t.Fatalf("got %d tokens, want only EOF", len(toks))
	}
	checkToken(t, toks[0], tokenx.EOF, "", 0, 1, 1)
}

func TestUnicodeName(t *testing.T) {
	toks := collect(t, "café")
	checkToken(t, toks[0], tokenx.ID, "café", 0, 1, 1)
	checkToken(t, toks[1], tokenx.EOF, "", 4, 1, 5)
}

func TestTabsCountOneColumnEach(t *testing.T) {
	toks := collect(t, "\t\tvar")
	checkToken(t, toks[0], tokenx.KEYWORD_VAR, "var", 2, 1, 3)
}

func TestCRLFIsOneLineBreak(t *testing.T) {
	toks := collect(t, "a\r\nb")
	checkToken(t, toks[0], tokenx.ID, "a", 0, 1, 1)
	checkToken(t, toks[1], tokenx.ID, "b", 3, 2, 1)
	checkToken(t, toks[2], tokenx.EOF, "", 4, 2, 2)
}

func TestFinalNewline(t *testing.T) {
	toks := collect(t, "x\n")
	checkToken(t, toks[0], tokenx.ID, "x", 0, 1, 1)
	checkToken(t, toks[1], tokenx.EOF, "", 2, 2, 1)
}

func TestMultilinePositions(t *testing.T) {
	toks := collect(t, "var x = 1;\nvar y = 2;")
	checkToken(t, toks[0], tokenx.KEYWORD_VAR, "var", 0, 1, 1)
	checkToken(t, toks[5], tokenx.KEYWORD_VAR, "var", 11, 2, 1)
	checkToken(t, toks[6], tokenx.ID, "y", 15, 2, 5)
}

func TestAdjacentComments(t *testing.T) {
	toks := collect(t, "// a\n// b\nx")
	checkToken(t, toks[0], tokenx.ID, "x", 10, 3, 1)
}

func TestCommentAfterCode(t *testing.T) {
	toks := collect(t, "x // c\ny")
	checkToken(t, toks[0], tokenx.ID, "x", 0, 1, 1)
	checkToken(t, toks[1], tokenx.ID, "y", 7, 2, 1)
}

func TestDivisionIsNotComment(t *testing.T) {
	toks := collect(t, "6 / 2")
	checkToken(t, toks[0], tokenx.INTEGER, "6", 0, 1, 1)
	checkToken(t, toks[1], tokenx.SLASH, "/", 2, 1, 3)
	checkToken(t, toks[2], tokenx.INTEGER, "2", 4, 1, 5)
}

func TestSlashesInsideString(t *testing.T) {
	toks := collect(t, `"http://x"`)
	checkToken(t, toks[0], tokenx.STRING, `"http://x"`, 0, 1, 1)
}

func TestCommentAtEOF(t *testing.T) {
	toks := collect(t, "x // trailing")
	checkToken(t, toks[0], tokenx.ID, "x", 0, 1, 1)
	checkToken(t, toks[1], tokenx.EOF, "", 13, 1, 14)
}

func TestUnterminatedString(t *testing.T) {
	toks := collect(t, `"abc`)
	if len(toks) != 2 {
		t.Fatalf("got %d tokens, want ILLEGAL then EOF", len(toks))
	}
	checkToken(t, toks[0], tokenx.ILLEGAL, `"abc`, 0, 1, 1)
	checkToken(t, toks[1], tokenx.EOF, "", 4, 1, 5)
}

func TestEmptyString(t *testing.T) {
	toks := collect(t, `""`)
	checkToken(t, toks[0], tokenx.STRING, `""`, 0, 1, 1)
}

func TestClosedString(t *testing.T) {
	toks := collect(t, `"ok"`)
	checkToken(t, toks[0], tokenx.STRING, `"ok"`, 0, 1, 1)
}

func TestTrailingDecimalPoint(t *testing.T) {
	toks := collect(t, "999.")
	checkToken(t, toks[0], tokenx.INTEGER, "999", 0, 1, 1)
	checkToken(t, toks[1], tokenx.ILLEGAL, ".", 3, 1, 4)
	checkToken(t, toks[2], tokenx.EOF, "", 4, 1, 5)
}

func TestRealWithFraction(t *testing.T) {
	toks := collect(t, "999.0")
	checkToken(t, toks[0], tokenx.REAL, "999.0", 0, 1, 1)
	checkToken(t, toks[1], tokenx.EOF, "", 5, 1, 6)
}

func TestIllegalCharacterDiagnostic(t *testing.T) {
	l := New("var x = @;")
	for l.NextToken().Type != tokenx.EOF {
	}
	errs := l.Errors()
	if len(errs) != 1 {
		t.Fatalf("got %d diagnostics, want 1: %v", len(errs), errs)
	}
	if got := errs[0].Error(); got != "1:9: unexpected character '@'" {
		t.Fatalf("got %q", got)
	}
}

func TestUnterminatedStringDiagnostic(t *testing.T) {
	l := New(`var s = "oops`)
	for l.NextToken().Type != tokenx.EOF {
	}
	errs := l.Errors()
	if len(errs) != 1 {
		t.Fatalf("got %d diagnostics, want 1: %v", len(errs), errs)
	}
	if got := errs[0].Error(); got != "1:9: unterminated string" {
		t.Fatalf("got %q", got)
	}
}

func lexAll(t *testing.T, src string) (*Lexer, []tokenx.Token) {
	t.Helper()
	l := New(src)
	var toks []tokenx.Token
	for {
		tok := l.NextToken()
		toks = append(toks, tok)
		if tok.Type == tokenx.EOF {
			return l, toks
		}
	}
}

func TestStringEscapes(t *testing.T) {
	for _, src := range []string{`"a\"b"`, `"a\\b"`, `"a\nb"`, `"a\tb"`} {
		toks := collect(t, src)
		checkToken(t, toks[0], tokenx.STRING, src, 0, 1, 1)
	}
}

func TestUnknownEscape(t *testing.T) {
	l, _ := lexAll(t, `"a\q"`)
	errs := l.Errors()
	if len(errs) != 1 {
		t.Fatalf("got %d diagnostics, want 1: %v", len(errs), errs)
	}
	if got := errs[0].Error(); got != `1:1: unknown escape sequence \q` {
		t.Fatalf("got %q", got)
	}
}

func TestDanglingBackslash(t *testing.T) {
	l, toks := lexAll(t, `"a\`)
	if toks[0].Type != tokenx.ILLEGAL {
		t.Fatalf("got %s, want ILLEGAL", toks[0].Type)
	}
	errs := l.Errors()
	if len(errs) != 1 || errs[0].Error() != "1:1: unterminated string" {
		t.Fatalf("got %v", errs)
	}
}

func TestEscapedQuoteDoesNotCloseString(t *testing.T) {
	l, toks := lexAll(t, `"a\"`)
	if len(toks) != 2 || toks[0].Type != tokenx.ILLEGAL {
		t.Fatalf("escaped quote must not close the string: %v", toks)
	}
	if errs := l.Errors(); len(errs) != 1 || errs[0].Error() != "1:1: unterminated string" {
		t.Fatalf("got %v", errs)
	}
}

func TestBangVsNotEqual(t *testing.T) {
	toks := collect(t, "! !=")
	checkToken(t, toks[0], tokenx.BANG, "!", 0, 1, 1)
	checkToken(t, toks[1], tokenx.NOT_EQ, "!=", 2, 1, 3)
}
