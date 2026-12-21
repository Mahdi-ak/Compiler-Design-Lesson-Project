package parserx

import (
	"compiler/ast"
	"compiler/lexer"
	"compiler/tokenx"
	"fmt"
	"strings"
	"testing"
	"time"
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
	case tokenx.BANG:
		return "!"
	}
	return string(t)
}

func dumpExpr(e ast.Expr) string {
	switch e := e.(type) {
	case nil:
		return "<nil>"
	case *ast.IntLit:
		return fmt.Sprintf("%d", e.Value)
	case *ast.RealLit:
		return fmt.Sprintf("%g", e.Value)
	case *ast.StringLit:
		return fmt.Sprintf("%q", e.Value)
	case *ast.BoolLit:
		return fmt.Sprintf("%t", e.Value)
	case *ast.Ident:
		return e.Name
	case *ast.Unary:
		return fmt.Sprintf("(%s@%d:%d %s)", sym(e.Op), e.Pos.Line, e.Pos.Col, dumpExpr(e.X))
	case *ast.Binary:
		return fmt.Sprintf("(%s@%d:%d %s %s)", sym(e.Op), e.Pos.Line, e.Pos.Col, dumpExpr(e.X), dumpExpr(e.Y))
	case *ast.Call:
		var parts []string
		for _, a := range e.Args {
			parts = append(parts, dumpExpr(a))
		}
		return fmt.Sprintf("%s(%s)", e.Name, strings.Join(parts, ", "))
	default:
		return fmt.Sprintf("<%T>", e)
	}
}

func dumpStmt(s ast.Stmt) string {
	switch s := s.(type) {
	case *ast.VarDecl:
		return fmt.Sprintf("var %s = %s", s.Name, dumpExpr(s.Value))
	case *ast.Assign:
		return fmt.Sprintf("%s = %s", s.Target.Name, dumpExpr(s.Value))
	case *ast.Block:
		if len(s.Stmts) == 0 {
			return "{}"
		}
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
	case *ast.Print:
		return fmt.Sprintf("print %s", dumpExpr(s.Value))
	case *ast.Return:
		return "return " + dumpExpr(s.Value)
	case *ast.ExprStmt:
		return dumpExpr(s.X)
	case *ast.FuncDecl:
		var params []string
		for _, param := range s.Params {
			params = append(params, param.Name+":"+param.Type.String())
		}
		var body []string
		for _, inner := range s.Body.Stmts {
			body = append(body, dumpStmt(inner))
		}
		return fmt.Sprintf("func %s(%s): %s { %s }", s.Name, strings.Join(params, ", "), s.ReturnType, strings.Join(body, "; "))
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

func litCol(t *testing.T, src string, e ast.Expr, lexeme string) {
	t.Helper()
	want := strings.Index(src, lexeme) + 1
	if got := e.Position(); got.Line != 1 || got.Col != want {
		t.Errorf("%T position = %d:%d, want 1:%d", e, got.Line, got.Col, want)
	}
}

func TestParseLiterals(t *testing.T) {
	src := `var a = 42; var b = 3.5; var s = "hi"; var t = true; var f = false;`
	stmts, diags := parse(t, src)
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	if len(stmts) != 5 {
		t.Fatalf("got %d statements, want 5", len(stmts))
	}

	if lit, ok := stmts[0].(*ast.VarDecl).Value.(*ast.IntLit); !ok || lit.Value != 42 {
		t.Fatalf("statement 0: got %T, want IntLit(42)", stmts[0].(*ast.VarDecl).Value)
	} else {
		litCol(t, src, lit, "42")
	}
	if lit, ok := stmts[1].(*ast.VarDecl).Value.(*ast.RealLit); !ok || lit.Value != 3.5 {
		t.Fatalf("statement 1: got %T, want RealLit(3.5)", stmts[1].(*ast.VarDecl).Value)
	} else {
		litCol(t, src, lit, "3.5")
	}
	if lit, ok := stmts[2].(*ast.VarDecl).Value.(*ast.StringLit); !ok || lit.Value != "hi" {
		t.Fatalf("statement 2: got %T, want StringLit(hi)", stmts[2].(*ast.VarDecl).Value)
	} else {
		litCol(t, src, lit, `"hi"`)
	}
	if lit, ok := stmts[3].(*ast.VarDecl).Value.(*ast.BoolLit); !ok || lit.Value != true {
		t.Fatalf("statement 3: got %T, want BoolLit(true)", stmts[3].(*ast.VarDecl).Value)
	} else {
		litCol(t, src, lit, "true")
	}
	if lit, ok := stmts[4].(*ast.VarDecl).Value.(*ast.BoolLit); !ok || lit.Value != false {
		t.Fatalf("statement 4: got %T, want BoolLit(false)", stmts[4].(*ast.VarDecl).Value)
	} else {
		litCol(t, src, lit, "false")
	}
}

func TestNumericConversionError(t *testing.T) {
	toks := []tokenx.Token{
		{Type: tokenx.KEYWORD_VAR, Lit: "var", Line: 1, Col: 1},
		{Type: tokenx.ID, Lit: "x", Line: 1, Col: 5},
		{Type: tokenx.ASSIGN, Lit: "=", Line: 1, Col: 7},
		{Type: tokenx.INTEGER, Lit: "99999999999999999999", Line: 1, Col: 9},
		{Type: tokenx.SEMICOLON, Lit: ";", Line: 1, Col: 29},
		{Type: tokenx.EOF, Line: 1, Col: 30},
	}
	stmts, diags := New(toks).Parse()
	if len(diags) != 1 {
		t.Fatalf("got %d diagnostics, want 1: %v", len(diags), diags)
	}
	if diags[0].Line != 1 || diags[0].Col != 9 {
		t.Fatalf("diagnostic at %d:%d, want 1:9", diags[0].Line, diags[0].Col)
	}
	if len(stmts) != 1 || stmts[0].(*ast.VarDecl).Value != nil {
		t.Fatalf("failed conversion should not produce a zero value")
	}
}

func TestParseFullPrecedence(t *testing.T) {
	stmts, diags := parse(t, "var x = true || false && 1 + 2 * -3 < 4 == false;")
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	want := "(||@1:14 true (&&@1:23 false (==@1:41 (<@1:37 (+@1:28 1 (*@1:32 2 (-@1:34 3))) 4) false)))"
	if got := dumpProgram(stmts); got != "var x = "+want {
		t.Fatalf("got %q, want %q", got, "var x = "+want)
	}
}

func TestParseLeftAssociativeSubtraction(t *testing.T) {
	stmts, diags := parse(t, "var x = 8 - 3 - 1;")
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	want := "var x = (-@1:15 (-@1:11 8 3) 1)"
	if got := dumpProgram(stmts); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestParseChainedUnaryMinus(t *testing.T) {
	stmts, diags := parse(t, "var x = --3;")
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	want := "var x = (-@1:9 (-@1:10 3))"
	if got := dumpProgram(stmts); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestParseParenthesesOverridePrecedence(t *testing.T) {
	stmts, diags := parse(t, "var x = 8 - (3 - 1);")
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	want := "var x = (-@1:11 8 (-@1:16 3 1))"
	if got := dumpProgram(stmts); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestParseNestedIfElse(t *testing.T) {
	src := "if (a) { if (b) { x = 1; } else { x = 2; } } else { x = 3; }"
	stmts, diags := parse(t, src)
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	want := "if a { if b { x = 1 } else { x = 2 } } else { x = 3 }"
	if got := dumpProgram(stmts); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestParseWhileFlag(t *testing.T) {
	stmts, diags := parse(t, "while (flag) {}")
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	if got := dumpProgram(stmts); got != "while flag {}" {
		t.Fatalf("got %q", got)
	}
}

func TestParseNumericConditionIsSyntaxOK(t *testing.T) {
	_, diags := parse(t, "if (1) {}")
	if len(diags) != 0 {
		t.Fatalf("numeric condition must parse, got %v", diags)
	}
}

func TestParseUnbracedElseRejected(t *testing.T) {
	_, diags := parse(t, "if (a) { x = 1; } else x = 2;")
	found := false
	for _, d := range diags {
		if strings.Contains(d.Msg, "expected { after else") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected an unbraced-else diagnostic, got %v", diags)
	}
}

func TestRecoveryKeepsFollowingDeclaration(t *testing.T) {
	stmts, diags := parse(t, "var x = ; var y = 2;")
	if len(diags) != 1 {
		t.Fatalf("got %d diagnostics, want 1: %v", len(diags), diags)
	}
	if len(stmts) != 2 {
		t.Fatalf("got %d statements, want the broken x and the kept y", len(stmts))
	}
	y, ok := stmts[1].(*ast.VarDecl)
	if !ok || y.Name != "y" {
		t.Fatalf("following declaration was lost: %#v", stmts[1])
	}
	if lit, ok := y.Value.(*ast.IntLit); !ok || lit.Value != 2 {
		t.Fatalf("y initializer = %#v", y.Value)
	}
}

func TestMissingSemicolonBeforeKeyword(t *testing.T) {
	for _, src := range []string{
		"var x = 1 var y = 2;",
		"var x = 1 if (a) {}",
		"var x = 1 while (a) {}",
	} {
		stmts, diags := parse(t, src)
		if len(diags) != 1 {
			t.Fatalf("%q: got %d diagnostics, want 1: %v", src, len(diags), diags)
		}
		if len(stmts) != 2 {
			t.Fatalf("%q: got %d statements, want 2", src, len(stmts))
		}
	}
}

func TestTwoIndependentErrors(t *testing.T) {
	_, diags := parse(t, "var x = ; var y = ;")
	if len(diags) != 2 {
		t.Fatalf("got %d diagnostics, want 2: %v", len(diags), diags)
	}
}

func TestMissingBrace(t *testing.T) {
	_, diags := parse(t, "if (a) { var x = 1;")
	if len(diags) == 0 {
		t.Fatal("expected a diagnostic for the missing }")
	}
}

func TestStrayBracesTerminate(t *testing.T) {
	done := make(chan int, 1)
	go func() {
		_, diags := parse(t, strings.Repeat("}", 100))
		done <- len(diags)
	}()
	select {
	case n := <-done:
		if n != 100 {
			t.Fatalf("got %d diagnostics for 100 stray braces", n)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("parser did not terminate on stray braces")
	}
}

func TestMissingExpressionLocation(t *testing.T) {
	_, diags := parse(t, "var x = ;")
	if len(diags) != 1 {
		t.Fatalf("got %d diagnostics, want 1: %v", len(diags), diags)
	}
	if got := diags[0].Error(); got != `1:9: expected expression, got SEMICOLON (";")` {
		t.Fatalf("got %q", got)
	}
}

func TestEOFLocation(t *testing.T) {
	_, diags := parse(t, "var x = 1")
	if len(diags) != 1 {
		t.Fatalf("got %d diagnostics, want 1: %v", len(diags), diags)
	}
	if got := diags[0].Error(); got != `1:10: expected ;, got EOF ("")` {
		t.Fatalf("got %q", got)
	}
}

func TestStringValueIsDecoded(t *testing.T) {
	stmts, diags := parse(t, `var x = "a\nb\t\"c\\d";`)
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	lit := stmts[0].(*ast.VarDecl).Value.(*ast.StringLit)
	if lit.Value != "a\nb\t\"c\\d" {
		t.Fatalf("got %q", lit.Value)
	}
}

func TestDoubleBangParses(t *testing.T) {
	stmts, diags := parse(t, "var x = !!true;")
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	if got := dumpProgram(stmts); got != "var x = (!@1:9 (!@1:10 true))" {
		t.Fatalf("got %q", got)
	}
}

func TestBangOnNumberStillParses(t *testing.T) {
	_, diags := parse(t, "var x = !1;")
	if len(diags) != 0 {
		t.Fatalf("!1 is a type error, not a syntax error: %v", diags)
	}
}

func TestParsePrint(t *testing.T) {
	stmts, diags := parse(t, "print(1 + 2);")
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	if got := dumpProgram(stmts); got != "print (+@1:9 1 2)" {
		t.Fatalf("got %q", got)
	}
}

func TestParseFunction(t *testing.T) {
	stmts, diags := parse(t, "func add(a: int, b: int): int { return a + b; }")
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	want := "func add(a:int, b:int): int { return (+@1:42 a b) }"
	if got := dumpProgram(stmts); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestParseCalls(t *testing.T) {
	stmts, diags := parse(t, "f(1, 2); var x = f(1); g();")
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	want := "f(1, 2); var x = f(1); g()"
	if got := dumpProgram(stmts); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestParseTopLevelReturn(t *testing.T) {
	stmts, diags := parse(t, "return 1;")
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	if got := dumpProgram(stmts); got != "return 1" {
		t.Fatalf("got %q", got)
	}
}

func TestParseUnknownType(t *testing.T) {
	_, diags := parse(t, "func f(x: foo): int { return 1; }")
	found := false
	for _, d := range diags {
		if strings.Contains(d.Msg, `unknown type "foo"`) {
			found = true
		}
	}
	if !found {
		t.Fatalf("got %v", diags)
	}
}
