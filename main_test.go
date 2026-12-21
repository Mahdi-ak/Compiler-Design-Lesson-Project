package main

import (
	"strings"
	"testing"
)

func TestNoSemanticChecksAfterSyntaxError(t *testing.T) {
	_, diags := analyze("var x = ; y = 1;")
	if len(diags) != 1 {
		t.Fatalf("got %d diagnostics, want 1: %v", len(diags), diags)
	}
	if strings.Contains(diags[0].Msg, "undeclared") {
		t.Fatalf("semantic diagnostic leaked past a syntax error: %v", diags[0])
	}
}

func TestUndeclaredNameAlone(t *testing.T) {
	_, diags := analyze("y = 1;")
	if len(diags) != 1 {
		t.Fatalf("got %d diagnostics, want 1: %v", len(diags), diags)
	}
	if got := diags[0].Error(); got != `1:1: undeclared variable "y"` {
		t.Fatalf("got %q", got)
	}
}
