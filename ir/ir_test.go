package ir

import (
	"compiler/lexer"
	"compiler/parserx"
	"compiler/sema"
	"compiler/tokenx"
	"testing"
)

func lower(t *testing.T, src string) *Program {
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
	return Lower(stmts, checked)
}

func checkListing(t *testing.T, src, want string) {
	t.Helper()
	if got := lower(t, src).String(); got != want {
		t.Fatalf("listing mismatch\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

func TestListingBasic(t *testing.T) {
	checkListing(t, "var x = 1; print(x);", `func main():
  t1 = 1
  x#0 = t1
  t2 = x#0
  print t2
`)
}

func TestListingShadowedSlots(t *testing.T) {
	checkListing(t, "var x = 1; { var x = 2; print(x); } print(x);", `func main():
  t1 = 1
  x#0 = t1
  t2 = 2
  x#1 = t2
  t3 = x#1
  print t3
  t4 = x#0
  print t4
`)
}

func TestListingShortCircuitAnd(t *testing.T) {
	checkListing(t, "print(false && (1 / 0 == 0));", `func main():
  t1 = false
  t2 = t1
  if_false t2 goto L1
  t3 = 1
  t4 = 0
  t5 = t3 / t4
  t6 = 0
  t7 = t5 == t6
  t2 = t7
L1:
  print t2
`)
}

func TestListingShortCircuitOr(t *testing.T) {
	checkListing(t, "print(true || false);", `func main():
  t1 = true
  t2 = t1
  if_false t2 goto L1
  goto L2
L1:
  t3 = false
  t2 = t3
L2:
  print t2
`)
}

func TestListingIfElse(t *testing.T) {
	checkListing(t, "if (true) { print(1); } else { print(2); }", `func main():
  t1 = true
  if_false t1 goto L1
  t2 = 1
  print t2
  goto L2
L1:
  t3 = 2
  print t3
L2:
`)
}

func TestListingWhile(t *testing.T) {
	checkListing(t, "var i = 0; while (i < 2) { i = i + 1; }", `func main():
  t1 = 0
  i#0 = t1
L1:
  t2 = i#0
  t3 = 2
  t4 = t2 < t3
  if_false t4 goto L2
  t5 = i#0
  t6 = 1
  t7 = t5 + t6
  i#0 = t7
  goto L1
L2:
`)
}

func TestListingFunctionWithConversion(t *testing.T) {
	checkListing(t, "func f(n: int): real { return n; } var x = f(1); print(x);", `func main():
  t1 = 1
  t2 = call f(t1)
  x#1 = t2
  t3 = x#1
  print t3

func f(n#0: int) -> real:
  t1 = n#0
  t2 = real(t1)
  return t2
`)

}

func TestJumpsResolveToLabels(t *testing.T) {
	prog := lower(t, "var i = 0; while (i < 2) { i = i + 1; }")
	labels := map[string]bool{}
	for _, in := range prog.Main.Instrs {
		if in.Op == OpLabel {
			labels[in.Label] = true
		}
	}
	for _, in := range prog.Main.Instrs {
		if (in.Op == OpJump || in.Op == OpJumpIfFalse) && !labels[in.Label] {
			t.Fatalf("jump to undefined label %q", in.Label)
		}
	}
}
