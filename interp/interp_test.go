package interp

import (
	"compiler/lexer"
	"compiler/parserx"
	"compiler/sema"
	"compiler/tokenx"
	"strings"
	"testing"
)

func run(t *testing.T, src string) (string, []tokenx.Diagnostic) {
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
	if _, semaDiags := sema.Check(stmts); len(semaDiags) > 0 {
		t.Fatalf("sema errors: %v", semaDiags)
	}
	var out strings.Builder
	diags := New(&out).Run(stmts)
	return out.String(), diags
}

func TestDeclareAndPrint(t *testing.T) {
	out, diags := run(t, "var x = 1; print(x);")
	if len(diags) != 0 || out != "1\n" {
		t.Fatalf("got (%q, %v)", out, diags)
	}
}

func TestScopedBlock(t *testing.T) {
	out, diags := run(t, "var x = 1; { var x = 2; print(x); } print(x);")
	if len(diags) != 0 || out != "2\n1\n" {
		t.Fatalf("got (%q, %v)", out, diags)
	}
}

func TestIfBranches(t *testing.T) {
	out, _ := run(t, "if (true) { print(1); } else { print(2); } if (false) { print(3); } else { print(4); }")
	if out != "1\n4\n" {
		t.Fatalf("got %q", out)
	}
}

func TestWhileLoop(t *testing.T) {
	out, diags := run(t, "var z = 3; while (z > 0) { print(z); z = z - 1; }")
	if len(diags) != 0 || out != "3\n2\n1\n" {
		t.Fatalf("got (%q, %v)", out, diags)
	}
}

func TestFreshLoopLocals(t *testing.T) {
	out, _ := run(t, "var x = 100; var i = 0; while (i < 2) { var x = i; print(x); i = i + 1; } print(x);")
	if out != "0\n1\n100\n" {
		t.Fatalf("got %q", out)
	}
}

func TestOuterUpdates(t *testing.T) {
	out, _ := run(t, "var x = 0; while (x < 3) { x = x + 1; } print(x);")
	if out != "3\n" {
		t.Fatalf("got %q", out)
	}
}

func TestStringConcat(t *testing.T) {
	out, _ := run(t, `print("a" + "b");`)
	if out != "ab\n" {
		t.Fatalf("got %q", out)
	}
}

func TestShortCircuitSkipsOperand(t *testing.T) {
	out, diags := run(t, "print(false && (1 / 0 == 0)); print(true || (1 / 0 == 0));")
	if len(diags) != 0 || out != "false\ntrue\n" {
		t.Fatalf("got (%q, %v)", out, diags)
	}
}

func TestIntegerDivisionByZero(t *testing.T) {
	out, diags := run(t, "print(1 / 0);")
	if out != "" {
		t.Fatalf("output %q, want none", out)
	}
	if len(diags) != 1 || diags[0].Error() != "1:9: division by zero" {
		t.Fatalf("got %v", diags)
	}
}

func TestRealDivisionByZero(t *testing.T) {
	_, diags := run(t, "print(1.0 / 0);")
	if len(diags) != 1 || diags[0].Error() != "1:11: division by zero" {
		t.Fatalf("got %v", diags)
	}
}

func TestOutputPreservedBeforeError(t *testing.T) {
	out, diags := run(t, "print(1); print(1 / 0);")
	if out != "1\n" {
		t.Fatalf("output %q, want the first line kept", out)
	}
	if len(diags) != 1 {
		t.Fatalf("got %v", diags)
	}
}

func TestWideningAtAssignment(t *testing.T) {
	out, diags := run(t, "var x = 1.5; x = 3; print(x / 2);")
	if len(diags) != 0 || out != "1.5\n" {
		t.Fatalf("got (%q, %v)", out, diags)
	}
}

func TestIntegerDivisionTruncatesTowardZero(t *testing.T) {
	out, _ := run(t, "print(7 / 2); print(-7 / 2);")
	if out != "3\n-3\n" {
		t.Fatalf("got %q", out)
	}
}

func TestArithmeticPrecedence(t *testing.T) {
	out, _ := run(t, "print(1 + 2 * 3);")
	if out != "7\n" {
		t.Fatalf("got %q", out)
	}
}

func TestComparisonsAndEquality(t *testing.T) {
	out, _ := run(t, `print(1 < 2); print(2.5 == 2.5); print("a" == "a"); print(1 == 1.0);`)
	if out != "true\ntrue\ntrue\ntrue\n" {
		t.Fatalf("got %q", out)
	}
}

func TestCallFramesSurviveRecursion(t *testing.T) {
	out, diags := run(t, "func f(n: int): int { var x = n * 10; if (n <= 1) { return x; } return x + f(n - 1); } print(f(3));")
	if len(diags) != 0 || out != "60\n" {
		t.Fatalf("got (%q, %v)", out, diags)
	}
}

func TestReturnThroughLoop(t *testing.T) {
	out, diags := run(t, "func f(): int { var i = 0; while (i < 3) { i = i + 1; if (i == 2) { return i * 10; } } return -1; } print(f());")
	if len(diags) != 0 || out != "20\n" {
		t.Fatalf("got (%q, %v)", out, diags)
	}
}

func TestReturnThroughNestedBlock(t *testing.T) {
	out, diags := run(t, "func f(): int { { return 3; } } print(f());")
	if len(diags) != 0 || out != "3\n" {
		t.Fatalf("got (%q, %v)", out, diags)
	}
}

func TestWideningAtArgumentsAndReturns(t *testing.T) {
	out, diags := run(t, "func half(x: real): real { return x / 2; } print(half(3));")
	if len(diags) != 0 || out != "1.5\n" {
		t.Fatalf("got (%q, %v)", out, diags)
	}
}

func TestZeroAndMultipleArgsWithNestedCalls(t *testing.T) {
	out, diags := run(t, "func add(a: int, b: int): int { return a + b; } func inc(x: int): int { return x + 1; } func zero(): int { return 0; } print(add(inc(1), zero()));")
	if len(diags) != 0 || out != "2\n" {
		t.Fatalf("got (%q, %v)", out, diags)
	}
}

func TestForwardCall(t *testing.T) {
	out, diags := run(t, "func f(): int { return g(); } func g(): int { return 7; } print(f());")
	if len(diags) != 0 || out != "7\n" {
		t.Fatalf("got (%q, %v)", out, diags)
	}
}

func TestFactorial(t *testing.T) {
	out, diags := run(t, "func f(n: int): int { if (n <= 1) { return 1; } return n * f(n - 1); } print(f(5));")
	if len(diags) != 0 || out != "120\n" {
		t.Fatalf("got (%q, %v)", out, diags)
	}
}
