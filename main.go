package main

import (
	"compiler/ast"
	"compiler/interp"
	"compiler/ir"
	"compiler/lexer"
	"compiler/parserx"
	"compiler/sema"
	"compiler/tokenx"
	"compiler/vm"
	"fmt"
	"io"
	"os"
	"strings"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run is the whole CLI: it reads one optional path or stdin and returns
// the process exit status.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	mode := "run"
	var paths []string
	for _, arg := range args {
		switch {
		case strings.HasPrefix(arg, "-"):
			switch arg {
			case "-tokens", "-ir", "-vm":
				name := arg[1:]
				if mode != "run" && mode != name {
					fmt.Fprintln(stderr, "conflicting options")
					return 1
				}
				mode = name
			default:
				fmt.Fprintf(stderr, "unknown option %q\n", arg)
				return 1
			}
		default:
			paths = append(paths, arg)
		}
	}
	if len(paths) > 1 {
		fmt.Fprintln(stderr, "expected at most one source path")
		return 1
	}

	var src []byte
	if len(paths) == 1 {
		data, err := os.ReadFile(paths[0])
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		src = data
	} else {
		data, err := io.ReadAll(stdin)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		src = data
	}

	if mode == "tokens" {
		return printTokens(string(src), stdout, stderr)
	}

	prog, diags := analyze(string(src))
	for _, d := range diags {
		fmt.Fprintln(stderr, d)
	}
	if len(diags) > 0 {
		return 1
	}

	if mode == "ir" {
		fmt.Fprint(stdout, ir.Lower(prog.stmts, prog.checked).String())
		return 0
	}

	if mode == "vm" {
		runtimeDiags := vm.New(ir.Lower(prog.stmts, prog.checked), stdout).Run()
		for _, d := range runtimeDiags {
			fmt.Fprintln(stderr, d)
		}
		if len(runtimeDiags) > 0 {
			return 1
		}
		return 0
	}

	runtimeDiags := interp.New(stdout).Run(prog.stmts)
	for _, d := range runtimeDiags {
		fmt.Fprintln(stderr, d)
	}
	if len(runtimeDiags) > 0 {
		return 1
	}
	return 0
}

func lexAll(src string) (*lexer.Lexer, []tokenx.Token) {
	lex := lexer.New(src)
	var tokens []tokenx.Token
	for {
		tok := lex.NextToken()
		tokens = append(tokens, tok)
		if tok.Type == tokenx.EOF {
			break
		}
	}
	return lex, tokens
}

func printTokens(src string, stdout, stderr io.Writer) int {
	lex, tokens := lexAll(src)
	for _, tok := range tokens {
		if tok.Type == tokenx.EOF {
			break
		}
		fmt.Fprintf(stdout, "%d:%d: %s %q\n", tok.Line, tok.Col, tok.Type, tok.Lit)
	}
	if errs := lex.Errors(); len(errs) > 0 {
		for _, d := range errs {
			fmt.Fprintln(stderr, d)
		}
		return 1
	}
	return 0
}

// program is a successfully checked source file.
type program struct {
	stmts   []ast.Stmt
	checked *sema.Checker
}

// analyze runs the front end and stops at the first failing stage.
func analyze(src string) (*program, []tokenx.Diagnostic) {
	lex, tokens := lexAll(src)
	if errs := lex.Errors(); len(errs) > 0 {
		return nil, errs
	}

	stmts, parseErrs := parserx.New(tokens).Parse()
	if len(parseErrs) > 0 {
		return nil, parseErrs
	}

	checked, semaErrs := sema.Check(stmts)
	if len(semaErrs) > 0 {
		return nil, semaErrs
	}
	return &program{stmts: stmts, checked: checked}, nil
}
