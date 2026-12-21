package parserx

import (
	"compiler/ast"
	"compiler/lexer"
	"compiler/tokenx"
	"fmt"
	"strings"
	"testing"
)

func parse(t *testing.T, src string) ([]ast.Stmt, []tokenx.Diagnostic) {
	t.Helper()
	l := lexer.New(src)
	var toks []tokenx.Token
	for {
		tok := l.NextToken()
		toks = append(toks, tok)
		if tok.Type == tokenx.EOF {
			break
		}
	}
	return New(toks).Parse()
}

func sym(t tokenx.TokenType) string {
	switch t {
	case tokenx.PLUS:
		return "+"
	case tokenx.MINUS:
		return "-"
	case tokenx.ASTERISK:
		return "*"
	case tokenx.SLASH:
		return "/"
	case tokenx.EQ:
		return "=="
	case tokenx.NOT_EQ:
		return "!="
	case tokenx.LT:
		return "<"
	case tokenx.GT:
		return ">"
	case tokenx.LTE:
		return "<="
	case tokenx.GTE:
		return ">="
	case tokenx.AND:
		return "&&"
	case tokenx.OR:
		return "||"
	}
	return string(t)
}

func dumpExpr(e ast.Expr) string {
	switch e := e.(type) {
	case nil:
		return "<nil>"
	case *ast.IntLit:
		return fmt.Sprintf("%d", e.Value)
	case *ast.Ident:
		return e.Name
	case *ast.Unary:
		return fmt.Sprintf("(%s %s)", sym(e.Op), dumpExpr(e.X))
	case *ast.Binary:
		return fmt.Sprintf("(%s@%d:%d %s %s)", sym(e.Op), e.Pos.Line, e.Pos.Col, dumpExpr(e.X), dumpExpr(e.Y))
	default:
		return fmt.Sprintf("<%T>", e)
	}
}

func dumpStmt(s ast.Stmt) string {
	switch s := s.(type) {
	case *ast.VarDecl:
		return fmt.Sprintf("var %s = %s", s.Name, dumpExpr(s.Value))
	case *ast.Assign:
		return fmt.Sprintf("%s = %s", s.Name, dumpExpr(s.Value))
	case *ast.Block:
		var parts []string
		for _, inner := range s.Stmts {
			parts = append(parts, dumpStmt(inner))
		}
		return "{ " + strings.Join(parts, "; ") + " }"
	case *ast.If:
		out := fmt.Sprintf("if %s %s", dumpExpr(s.Cond), dumpStmt(s.Then))
		if s.Else != nil {
			out += " else " + dumpStmt(s.Else)
		}
		return out
	case *ast.While:
		return fmt.Sprintf("while %s %s", dumpExpr(s.Cond), dumpStmt(s.Body))
	default:
		return fmt.Sprintf("<%T>", s)
	}
}

func dumpProgram(stmts []ast.Stmt) string {
	var parts []string
	for _, s := range stmts {
		parts = append(parts, dumpStmt(s))
	}
	return strings.Join(parts, "; ")
}

func TestParseDeclaration(t *testing.T) {
	stmts, diags := parse(t, "var x = 1;")
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	if got := dumpProgram(stmts); got != "var x = 1" {
		t.Fatalf("got %q", got)
	}
}

func TestParseAssignment(t *testing.T) {
	stmts, diags := parse(t, "x = 2;")
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	if got := dumpProgram(stmts); got != "x = 2" {
		t.Fatalf("got %q", got)
	}
}

func TestParseGrouping(t *testing.T) {
	stmts, diags := parse(t, "var x = (1 + 2) * 3;")
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	want := "var x = (*@1:17 (+@1:12 1 2) 3)"
	if got := dumpProgram(stmts); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestParseBinaryPrecedenceAndPositions(t *testing.T) {
	stmts, diags := parse(t, "var x = 1 + 2 * 3;")
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	want := "var x = (+@1:11 1 (*@1:15 2 3))"
	if got := dumpProgram(stmts); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestParseBlock(t *testing.T) {
	stmts, diags := parse(t, "{ var x = 1; }")
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	if got := dumpProgram(stmts); got != "{ var x = 1 }" {
		t.Fatalf("got %q", got)
	}
}

func TestParseIf(t *testing.T) {
	stmts, diags := parse(t, "if (x < 3) { x = 1; }")
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	want := "if (<@1:7 x 3) { x = 1 }"
	if got := dumpProgram(stmts); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestParseWhile(t *testing.T) {
	stmts, diags := parse(t, "while (x < 3) { x = x + 1; }")
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	want := "while (<@1:10 x 3) { x = (+@1:23 x 1) }"
	if got := dumpProgram(stmts); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestParseEmptyInput(t *testing.T) {
	stmts, diags := parse(t, "")
	if len(stmts) != 0 || len(diags) != 0 {
		t.Fatalf("got %d statements, %d diagnostics", len(stmts), len(diags))
	}
}
