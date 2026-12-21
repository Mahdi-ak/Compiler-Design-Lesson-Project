package vm

import (
	"compiler/ast"
	"compiler/interp"
	"compiler/ir"
	"compiler/lexer"
	"compiler/parserx"
	"compiler/sema"
	"compiler/tokenx"
	"strings"
	"testing"
)

func compile(t *testing.T, src string) ([]ast.Stmt, *sema.Checker) {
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
	stmts, parseDiags := parserx.New(toks).Parse()
	if len(parseDiags) > 0 {
		t.Fatalf("parse errors: %v", parseDiags)
	}
	checked, semaDiags := sema.Check(stmts)
	if len(semaDiags) > 0 {
		t.Fatalf("sema errors: %v", semaDiags)
	}
	return stmts, checked
}

func runEngines(t *testing.T, src string) (interpOut, vmOut string, interpDiags, vmDiags []tokenx.Diagnostic) {
	t.Helper()
	stmts, checked := compile(t, src)
	var a, b strings.Builder
	interpDiags = interp.New(&a).Run(stmts)
	vmDiags = New(ir.Lower(stmts, checked), &b).Run()
	return a.String(), b.String(), interpDiags, vmDiags
}

func checkBoth(t *testing.T, src, want string) {
	t.Helper()
	iOut, vOut, iDiags, vDiags := runEngines(t, src)
	if len(iDiags) != 0 || len(vDiags) != 0 {
		t.Fatalf("%q: interp %v, vm %v", src, iDiags, vDiags)
	}
	if iOut != want {
		t.Errorf("%q: interp output %q, want %q", src, iOut, want)
	}
	if vOut != want {
		t.Errorf("%q: vm output %q, want %q", src, vOut, want)
	}
}

func TestRecursionWithLiveCallerTemporaries(t *testing.T) {
	checkBoth(t, "func f(n: int): int { var x = n * 10; if (n <= 1) { return x; } return x + f(n - 1); } print(f(3));", "60\n")
}

func TestNestedScopes(t *testing.T) {
	checkBoth(t, "var x = 1; { var x = 2; print(x); } print(x);", "2\n1\n")
}

func TestLoops(t *testing.T) {
	checkBoth(t, "var z = 3; while (z > 0) { print(z); z = z - 1; }", "3\n2\n1\n")
}

func TestShortCircuit(t *testing.T) {
	checkBoth(t, "print(false && (1 / 0 == 0)); print(true || (1 / 0 == 0));", "false\ntrue\n")
}

func TestWidening(t *testing.T) {
	checkBoth(t, "var x = 1.5; x = 3; print(x / 2);", "1.5\n")
}

func TestFactorial(t *testing.T) {
	checkBoth(t, "func f(n: int): int { if (n <= 1) { return 1; } return n * f(n - 1); } print(f(5));", "120\n")
}

func TestWidenedArgumentsAndReturns(t *testing.T) {
	checkBoth(t, "func half(x: real): real { return x / 2; } print(half(3));", "1.5\n")
}

func TestReturnThroughLoop(t *testing.T) {
	checkBoth(t, "func f(): int { var i = 0; while (i < 3) { i = i + 1; if (i == 2) { return i * 10; } } return -1; } print(f());", "20\n")
}

func TestRuntimeFailureParity(t *testing.T) {
	iOut, vOut, iDiags, vDiags := runEngines(t, "print(1); print(1 / 0);")
	if iOut != "1\n" || vOut != "1\n" {
		t.Fatalf("output before the error: interp %q, vm %q", iOut, vOut)
	}
	if len(iDiags) != 1 || len(vDiags) != 1 {
		t.Fatalf("diagnostics: interp %v, vm %v", iDiags, vDiags)
	}
	if iDiags[0].Error() != vDiags[0].Error() {
		t.Fatalf("interp %q, vm %q", iDiags[0], vDiags[0])
	}
	if vDiags[0].Error() != "1:19: division by zero" {
		t.Fatalf("vm diagnostic %q", vDiags[0])
	}
}
