package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

var binaryPath string

// TestMain builds the real binary once so the CLI tests exercise it the
// way a user does.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "compiler-cli-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	binaryPath = filepath.Join(dir, "compiler")
	if out, err := exec.Command("go", "build", "-o", binaryPath, ".").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build failed: %v\n%s", err, out)
		os.RemoveAll(dir)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func runCLI(t *testing.T, stdin string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binaryPath, args...)
	cmd.Stdin = strings.NewReader(stdin)
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatal("compiler did not finish in time")
	}
	if err != nil {
		exitErr, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("run: %v", err)
		}
		code = exitErr.ExitCode()
	}
	return out.String(), errOut.String(), code
}

func writeSource(t *testing.T, src string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "input.src")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCLIFileStdinEquivalence(t *testing.T) {
	src := "y = 1;\n"
	path := writeSource(t, src)

	fileOut, fileErr, fileCode := runCLI(t, "", path)
	stdinOut, stdinErr, stdinCode := runCLI(t, src)

	if fileOut != stdinOut || fileErr != stdinErr || fileCode != stdinCode {
		t.Fatalf("file (%q, %q, %d) differs from stdin (%q, %q, %d)",
			fileOut, fileErr, fileCode, stdinOut, stdinErr, stdinCode)
	}
	if fileCode != 1 {
		t.Fatalf("exit status = %d, want 1", fileCode)
	}
	if !strings.Contains(fileErr, `1:1: undeclared variable "y"`) {
		t.Fatalf("stderr = %q", fileErr)
	}
}

func TestCLIEmptyInput(t *testing.T) {
	out, errOut, code := runCLI(t, "")
	if out != "" || errOut != "" || code != 0 {
		t.Fatalf("got (%q, %q, %d), want empty success", out, errOut, code)
	}
}

func TestCLIMissingFile(t *testing.T) {
	_, errOut, code := runCLI(t, "", filepath.Join(t.TempDir(), "nope.src"))
	if code != 1 || errOut == "" {
		t.Fatalf("got (%q, %d), want a failure", errOut, code)
	}
}

func TestCLIBadOption(t *testing.T) {
	_, errOut, code := runCLI(t, "", "-bogus")
	if code != 1 || !strings.Contains(errOut, "unknown option") {
		t.Fatalf("got (%q, %d)", errOut, code)
	}
}

func TestCLIExcessPaths(t *testing.T) {
	a := writeSource(t, "var x = 1;")
	b := writeSource(t, "var y = 2;")
	_, errOut, code := runCLI(t, "", a, b)
	if code != 1 || !strings.Contains(errOut, "at most one source path") {
		t.Fatalf("got (%q, %d)", errOut, code)
	}
}

func TestCLITokenOutput(t *testing.T) {
	path := writeSource(t, "var x = 1;\n")
	out, errOut, code := runCLI(t, "", "-tokens", path)
	if code != 0 || errOut != "" {
		t.Fatalf("got (%q, %d)", errOut, code)
	}
	want := "1:1: VAR \"var\"\n1:5: ID \"x\"\n1:7: ASSIGN \"=\"\n1:9: Integer \"1\"\n1:10: SEMICOLON \";\"\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
	if strings.Contains(out, "EOF") {
		t.Fatal("token listing must omit EOF")
	}
}

func TestCLITokenOutputFailsOnLexicalError(t *testing.T) {
	out, errOut, code := runCLI(t, `var s = "oops`)
	if code != 1 {
		t.Fatalf("exit status = %d, want 1", code)
	}
	if out != "" || !strings.Contains(errOut, "1:9: unterminated string") {
		t.Fatalf("got (%q, %q)", out, errOut)
	}
}

func TestCLIPrintsAndRuns(t *testing.T) {
	out, errOut, code := runCLI(t, `print(1 + 2);`)
	if out != "3\n" || errOut != "" || code != 0 {
		t.Fatalf("got (%q, %q, %d)", out, errOut, code)
	}
}

func TestCLIRuntimeError(t *testing.T) {
	out, errOut, code := runCLI(t, `print(1); print(1 / 0);`)
	if out != "1\n" || code != 1 {
		t.Fatalf("got (%q, %d)", out, code)
	}
	if !strings.Contains(errOut, "1:19: division by zero") {
		t.Fatalf("stderr = %q", errOut)
	}
}

func TestCLIIRListing(t *testing.T) {
	path := writeSource(t, "var x = 1; print(x);")
	out, errOut, code := runCLI(t, "", "-ir", path)
	if code != 0 || errOut != "" {
		t.Fatalf("got (%q, %d)", errOut, code)
	}
	want := "func main():\n  t1 = 1\n  x#0 = t1\n  t2 = x#0\n  print t2\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestCLIConflictingModes(t *testing.T) {
	_, errOut, code := runCLI(t, "var x = 1;", "-tokens", "-ir")
	if code != 1 || !strings.Contains(errOut, "conflicting") {
		t.Fatalf("got (%q, %d)", errOut, code)
	}
}

func TestCLIVM(t *testing.T) {
	out, errOut, code := runCLI(t, "print(2 * 3);", "-vm")
	if out != "6\n" || errOut != "" || code != 0 {
		t.Fatalf("got (%q, %q, %d)", out, errOut, code)
	}
}

func TestCLIVMRuntimeError(t *testing.T) {
	out, errOut, code := runCLI(t, "print(1 / 0);", "-vm")
	if code != 1 || out != "" || !strings.Contains(errOut, "1:9: division by zero") {
		t.Fatalf("got (%q, %q, %d)", out, errOut, code)
	}
}
