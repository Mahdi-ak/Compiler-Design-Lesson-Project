package sema

import (
	"compiler/ast"
	"compiler/lexer"
	"compiler/parserx"
	"compiler/tokenx"
	"strings"
	"testing"
)

func parse(t *testing.T, src string) []ast.Stmt {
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
	if errs := l.Errors(); len(errs) > 0 {
		t.Fatalf("lex errors: %v", errs)
	}
	stmts, diags := parserx.New(toks).Parse()
	if len(diags) > 0 {
		t.Fatalf("parse errors: %v", diags)
	}
	return stmts
}

// idents returns identifier uses (and assignment targets) in source order.
func idents(stmts []ast.Stmt) []*ast.Ident {
	var out []*ast.Ident
	var expr func(e ast.Expr)
	expr = func(e ast.Expr) {
		switch e := e.(type) {
		case *ast.Ident:
			out = append(out, e)
		case *ast.Unary:
			expr(e.X)
		case *ast.Binary:
			expr(e.X)
			expr(e.Y)
		}
	}
	var stmt func(s ast.Stmt)
	stmt = func(s ast.Stmt) {
		switch s := s.(type) {
		case *ast.VarDecl:
			expr(s.Value)
		case *ast.Assign:
			out = append(out, s.Target)
			expr(s.Value)
		case *ast.Block:
			for _, inner := range s.Stmts {
				stmt(inner)
			}
		case *ast.If:
			expr(s.Cond)
			stmt(s.Then)
			if s.Else != nil {
				stmt(s.Else)
			}
		case *ast.While:
			expr(s.Cond)
			stmt(s.Body)
		}
	}
	for _, s := range stmts {
		stmt(s)
	}
	return out
}

func TestShadowingResolvesToNearest(t *testing.T) {
	stmts := parse(t, "var x = 1; { var x = 2; x = 3; } x = 4;")
	c, diags := Check(stmts)
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	ids := idents(stmts)
	if len(ids) != 2 {
		t.Fatalf("got %d identifier uses, want 2", len(ids))
	}
	inner := c.Resolved[ids[0]]
	outer := c.Resolved[ids[1]]
	if inner == nil || outer == nil {
		t.Fatalf("unresolved: inner=%v outer=%v", inner, outer)
	}
	if inner == outer {
		t.Fatal("inner assignment should resolve to the shadowing declaration")
	}
	if inner.Slot == outer.Slot {
		t.Fatal("shadowed declarations must get distinct slots")
	}
	if inner.Pos != (ast.Pos{Line: 1, Col: 14}) {
		t.Fatalf("inner declaration at %v, want 1:14", inner.Pos)
	}
	if outer.Pos != (ast.Pos{Line: 1, Col: 1}) {
		t.Fatalf("outer declaration at %v, want 1:1", outer.Pos)
	}
}

func TestOuterAssignment(t *testing.T) {
	stmts := parse(t, "var x = 1; { x = 2; }")
	c, diags := Check(stmts)
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	ids := idents(stmts)
	sym := c.Resolved[ids[0]]
	if sym == nil || sym.Pos != (ast.Pos{Line: 1, Col: 1}) || sym.Slot != 0 {
		t.Fatalf("write resolved to %+v, want the outer declaration", sym)
	}
}

func TestSelfReference(t *testing.T) {
	_, diags := Check(parse(t, "var x = x;"))
	if len(diags) != 1 {
		t.Fatalf("got %d diagnostics, want 1: %v", len(diags), diags)
	}
	if got := diags[0].Error(); got != `1:9: undeclared variable "x"` {
		t.Fatalf("got %q", got)
	}
}

func TestUseAfterBlockExit(t *testing.T) {
	_, diags := Check(parse(t, "{ var y = 1; } y = 2;"))
	if len(diags) != 1 {
		t.Fatalf("got %d diagnostics, want 1: %v", len(diags), diags)
	}
	if got := diags[0].Error(); got != `1:16: undeclared variable "y"` {
		t.Fatalf("got %q", got)
	}
}

func TestSameScopeDuplicate(t *testing.T) {
	_, diags := Check(parse(t, "var x = 1; var x = 2;"))
	if len(diags) != 1 {
		t.Fatalf("got %d diagnostics, want 1: %v", len(diags), diags)
	}
	if got := diags[0].Error(); got != `1:12: duplicate declaration of "x"` {
		t.Fatalf("got %q", got)
	}
}

func TestTypeInference(t *testing.T) {
	stmts := parse(t, `var i = 1; var r = 1.5; var s = "a"; var b = true;`)
	c, diags := Check(stmts)
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	want := []ast.Type{ast.Int, ast.Real, ast.String, ast.Bool}
	for i, s := range stmts {
		decl := s.(*ast.VarDecl)
		if got := c.Types[decl.Value]; got != want[i] {
			t.Errorf("%s inferred %s, want %s", decl.Name, got, want[i])
		}
	}
}

func TestTypeRuleTable(t *testing.T) {
	tests := []struct {
		src string
		err bool
	}{
		// unary minus
		{"var x = -1;", false},
		{"var x = -1.5;", false},
		{"var x = -true;", true},
		{"var x = -\"a\";", true},
		// arithmetic
		{"var x = 1 + 2;", false},
		{"var x = 1 + 2.5;", false},
		{"var x = 2.5 + 1;", false},
		{"var x = 2.5 + 2.5;", false},
		{"var x = \"a\" + \"b\";", false},
		{"var x = \"a\" + 1;", true},
		{"var x = true + 1;", true},
		{"var x = \"a\" - \"b\";", true},
		{"var x = 1 * 2.5;", false},
		{"var x = 4 / 2;", false},
		// comparisons
		{"var x = 1 < 2;", false},
		{"var x = 1 < 2.5;", false},
		{"var x = 2.5 >= 1;", false},
		{"var x = true < 1;", true},
		// equality
		{"var x = 1 == 1;", false},
		{"var x = 1 == 1.5;", false},
		{"var x = \"a\" == \"b\";", false},
		{"var x = true == false;", false},
		{"var x = \"a\" == 1;", true},
		{"var x = 1 != 2.5;", false},
		// logical
		{"var x = true && false;", false},
		{"var x = true || false;", false},
		{"var x = true && 1;", true},
		// assignment
		{"var x = 1; x = 2;", false},
		{"var x = 1.5; x = 3;", false},
		{"var x = 1; x = 2.5;", true},
		{"var x = 1; x = \"a\";", true},
		// conditions
		{"if (true) {}", false},
		{"while (false) {}", false},
		{"if (1) {}", true},
		{"while (1) {}", true},
	}
	for _, tt := range tests {
		_, diags := Check(parse(t, tt.src))
		if (len(diags) > 0) != tt.err {
			t.Errorf("%q: got %v, want error=%v", tt.src, diags, tt.err)
		}
	}
}

func TestWideningPreservesVariableType(t *testing.T) {
	stmts := parse(t, "var x = 1.5; x = 3;")
	c, diags := Check(stmts)
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	sym := c.Resolved[stmts[1].(*ast.Assign).Target]
	if sym == nil || sym.Type != ast.Real {
		t.Fatalf("x became %+v, want real", sym)
	}
	if got := c.Types[stmts[1].(*ast.Assign).Value]; got != ast.Int {
		t.Fatalf("assigned expression is %s, want int", got)
	}
}

func TestSuppressFollowOnTypeErrors(t *testing.T) {
	_, diags := Check(parse(t, "var x = 1 + true; x = 2;"))
	if len(diags) != 1 {
		t.Fatalf("got %d diagnostics, want only the operand error: %v", len(diags), diags)
	}
	if _, diags := Check(parse(t, "var x = y + 1;")); len(diags) != 1 {
		t.Fatalf("undeclared operand should give one error, got %v", diags)
	}
}

func TestLogicalNot(t *testing.T) {
	if _, diags := Check(parse(t, "var x = !!true;")); len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	_, diags := Check(parse(t, "var x = !1;"))
	if len(diags) != 1 {
		t.Fatalf("got %d diagnostics, want 1: %v", len(diags), diags)
	}
	if _, diags := Check(parse(t, "var x = true != false;")); len(diags) != 0 {
		t.Fatalf("!= must survive unary !: %v", diags)
	}
}

func checkOK(t *testing.T, src string) *Checker {
	t.Helper()
	c, diags := Check(parse(t, src))
	if len(diags) != 0 {
		t.Fatalf("%q: unexpected diagnostics: %v", src, diags)
	}
	return c
}

func wantError(t *testing.T, src, substr string) {
	t.Helper()
	_, diags := Check(parse(t, src))
	if len(diags) == 0 {
		t.Fatalf("%q: expected an error", src)
	}
	for _, d := range diags {
		if strings.Contains(d.Msg, substr) {
			return
		}
	}
	t.Fatalf("%q: got %v, want an error containing %q", src, diags, substr)
}

func TestFunctionsAccepted(t *testing.T) {
	for _, src := range []string{
		"func add(a: int, b: int): int { return a + b; } print(add(1, 2));",
		"func fact(n: int): int { if (n <= 1) { return 1; } return n * fact(n - 1); } print(fact(5));",
		"func f(): int { return g(); } func g(): int { return 1; }",
		"func f(): int { return 1; } print(f());",
		"func inc(x: int): int { return x + 1; } print(inc(inc(1)));",
		"func f(b: bool): int { if (b) { return 1; } else { return 2; } }",
		"func f(b: bool): int { if (b) { return 1; } return 2; }",
		"func f(): int { return 1; } f();",
	} {
		checkOK(t, src)
	}
}

func TestFunctionErrors(t *testing.T) {
	tests := []struct{ src, want string }{
		{"func f(): int { return 1; } func f(): int { return 2; }", "duplicate function"},
		{"func f(x: int, x: int): int { return x; }", "duplicate parameter"},
		{"func f(): int { return g(); }", "unknown function"},
		{"func f(x: int): int { return x; } var y = f();", "expects 1 arguments, got 0"},
		{"func f(x: int): int { return x; } var y = f(1.5);", "cannot pass"},
		{"func f(): int { return \"a\"; }", "cannot return"},
		{"func f(): int { func g(): int { return 1; } return 0; }", "top level"},
		{"return 1;", "return outside"},
		{"var x = 1; func f(): int { return x; }", `undeclared variable "x"`},
		{"func g(): int { var y = 1; return f(); } func f(): int { return y; }", `undeclared variable "y"`},
		{"func f(b: bool): int { if (b) { return 1; } }", "missing return"},
		{"func f(): int { while (true) { return 1; } }", "missing return"},
	}
	for _, tt := range tests {
		wantError(t, tt.src, tt.want)
	}
}
