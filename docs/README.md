# Simple Compiler

A small compiler for a typed, C-like teaching language, written in Go with
only the standard library. It runs the full pipeline: lexer, recursive
descent parser, AST, semantic checker, then either a tree-walking
interpreter or a three-address IR executed by a virtual machine.

## Build and run

Requires Go 1.25.1 or newer.

```sh
go build -o compiler .
```

```text
compiler [-tokens|-ir|-vm] [path]
```

- One optional source path, otherwise the program is read from stdin.
- Default mode checks the program and interprets it.
- `-tokens` prints the lexer listing only: `line:col: TYPE "lexeme"`, without
  the final EOF token. Lexical errors still fail.
- `-ir` prints the checked three-address listing and runs nothing.
- `-vm` executes the IR on the virtual machine instead of the interpreter.
- Conflicting modes (for example `-tokens -ir`) are rejected.
- Errors go to stderr and the exit status is 1. A successful run exits 0.

## Language

```ebnf
program    = { function | statement } EOF .
function   = "func" ID "(" [ param { "," param } ] ")" ":" type block .
param      = ID ":" type .
type       = "int" | "real" | "string" | "bool" .
block      = "{" { statement } "}" .
statement  = "var" ID "=" expr ";" | ID "=" expr ";" | block
           | "if" "(" expr ")" block [ "else" block ]
           | "while" "(" expr ")" block | "print" "(" expr ")" ";"
           | "return" expr ";" | call ";" .
call       = ID "(" [ expr { "," expr } ] ")" .
expr       = logicAnd { "||" logicAnd } .
logicAnd   = equality { "&&" equality } .
equality   = relation { ("==" | "!=") relation } .
relation   = sum { ("<" | ">" | "<=" | ">=") sum } .
sum        = product { ("+" | "-") product } .
product    = unary { ("*" | "/") unary } .
unary      = ("-" | "!") unary | primary .
primary    = INTEGER | REAL | STRING | "true" | "false" | call | ID | "(" expr ")" .
```

Comments start with `//` and run to the end of the line. Strings support
exactly the escapes `\"`, `\\`, `\n` and `\t`.

### Precedence

From lowest to highest: `||`, `&&`, `== !=`, `< > <= >=`, `+ -`, `* /`,
unary `- !`. All binary operators are left associative.

### Types

| Operation | Accepted inputs | Result |
|---|---|---|
| Unary `-` | int or real | same type |
| Binary `+ - * /` | two numbers | real if either is real, otherwise int |
| String `+` | two strings | string |
| `< > <= >=` | two numbers | bool |
| `== !=` | same type, or two numbers | bool |
| `&&`, `\|\|`, `!` | bool operands | bool |
| `if`, `while` | bool condition | statement |
| Assignment | same type, or int into real | destination type |

Variables have a fixed type from their initializer. Assigning an int to a
real variable widens the value but keeps the variable real. Assigning a
real to an int variable is an error.

### Scope

- Blocks create nested scopes and inner declarations shadow outer ones.
- A variable's initializer cannot see the variable being declared.
- Functions are a separate namespace. A function body sees only function
  signatures, its parameters and its own locals: no globals, no caller
  variables.
- Parameters share the function body's outer scope.
- Every function must return a value on every path. Both branches of an
  `if` returning counts, and so does an unconditional return after a
  branch. Loops are treated conservatively.

### Execution

- Everything is evaluated left to right.
- `&&` and `||` short-circuit at runtime, but both sides are type checked.
- Integer division truncates toward zero. Dividing by zero, integer or
  real, is a runtime error reported at the operator.
- `print` writes one value per line: lowercase booleans, decoded strings
  and concise decimal numbers.

## Examples

`examples/countdown.src` is a terminating loop:

```text
var z = 3; while (z > 0) { print(z); z = z - 1; }
```

```console
$ ./compiler examples/countdown.src
3
2
1
$ ./compiler < examples/countdown.src
3
2
1
$ ./compiler -vm examples/countdown.src
3
2
1
```

Token listing:

```console
$ ./compiler -tokens examples/countdown.src
1:1: VAR "var"
1:5: ID "z"
1:7: ASSIGN "="
1:9: Integer "3"
1:10: SEMICOLON ";"
1:12: WHILE "while"
1:18: LPAREN "("
1:19: ID "z"
1:21: GT ">"
1:23: Integer "0"
1:24: RPAREN ")"
1:26: LBRACE "{"
1:28: PRINT "print"
1:33: LPAREN "("
1:34: ID "z"
1:35: RPAREN ")"
1:36: SEMICOLON ";"
1:38: ID "z"
1:40: ASSIGN "="
1:42: ID "z"
1:44: MINUS "-"
1:46: Integer "1"
1:47: SEMICOLON ";"
1:49: RBRACE "}"
```

IR for `examples/factorial.src`:

```console
$ ./compiler -ir examples/factorial.src
func main():
  t1 = 5
  t2 = call f(t1)
  print t2

func f(n#0: int) -> int:
  t1 = n#0
  t2 = 1
  t3 = t1 <= t2
  if_false t3 goto L1
  t4 = 1
  return t4
L1:
  t5 = n#0
  t6 = n#0
  t7 = 1
  t8 = t6 - t7
  t9 = call f(t8)
  t10 = t5 * t9
  return t10
```

A runtime error (`examples/zero.src` holds `print(1 / 0);`):

```console
$ ./compiler examples/zero.src
1:9: division by zero
$ echo $?
1
```

Front-end errors use the same `line:col: message` format and stop before
execution:

```console
$ ./compiler examples/quote.src
1:9: unterminated string
$ ./compiler examples/syntax.src
1:9: expected expression, got SEMICOLON (";")
$ ./compiler examples/type.src
1:12: cannot assign real to int
```

## Project layout

```text
main.go        CLI, mode selection, pipeline
tokenx/        token types, tokens, diagnostics
lexer/         scanner with line/column tracking
ast/           expression and statement nodes
parserx/       recursive descent parser with error recovery
sema/          scopes, name resolution and type checking
interp/        tree-walking interpreter
ir/            three-address lowering and deterministic listing
vm/            IR virtual machine
examples/      sources with recorded expectations
```

## Testing

```sh
go vet ./...
go test ./...
```

Tests discover every `examples/*.src`, compare it with the recorded
`examples/expectations.json` (stage, stdout, stderr, status) and fail if a
source lacks an expectation. Executable examples run on both engines.
