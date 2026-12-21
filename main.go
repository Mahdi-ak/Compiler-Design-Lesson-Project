package main

import (
	"bufio"
	"compiler/lexer"
	"compiler/parserx"
	"compiler/sema"
	"compiler/tokenx"
	"fmt"
	"io"
	"os"
)

func main() {
	info, err := os.Stdin.Stat()
	if err != nil {
		fmt.Println("error:", err)
		return
	}

	var input string
	if (info.Mode() & os.ModeCharDevice) != 0 {
		scanner := bufio.NewScanner(os.Stdin)
		var all string
		for scanner.Scan() {
			all += scanner.Text() + "\n"
		}
		input = all
	} else {
		bytes, _ := io.ReadAll(os.Stdin)
		input = string(bytes)
	}

	if input == "" {
		input = "var1 123 45.67 _ok 999. .notok abc_123\n\t42\n"
	}

	_, diags := analyze(input)
	for _, d := range diags {
		fmt.Fprintln(os.Stderr, d)
	}
}

// analyze runs the front end and stops at the first failing stage.
func analyze(src string) (*sema.Checker, []tokenx.Diagnostic) {
	lex := lexer.New(src)
	var tokens []tokenx.Token
	for {
		tok := lex.NextToken()
		tokens = append(tokens, tok)
		if tok.Type == tokenx.EOF {
			break
		}
	}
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
	return checked, nil
}
