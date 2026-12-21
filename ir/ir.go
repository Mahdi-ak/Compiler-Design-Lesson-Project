// Package ir lowers a checked AST into structured three-address code.
package ir

import (
	"compiler/ast"
	"compiler/sema"
	"compiler/tokenx"
	"fmt"
	"strconv"
	"strings"
)

type Op int

const (
	OpConst       Op = iota // Dest = constant (Type says how to read X)
	OpCopy                  // Dest = X
	OpBinary                // Dest = X Tok Y
	OpUnary                 // Dest = Tok X
	OpConvert               // Dest = real(X)
	OpPrint                 // print X
	OpLabel                 // Label:
	OpJump                  // goto Label
	OpJumpIfFalse           // if_false X goto Label
	OpCall                  // Dest = call Fn(Args)
	OpReturn                // return [X]
)

// Instr is one IR instruction. Which fields matter depends on Op.
type Instr struct {
	Op    Op
	Tok   tokenx.TokenType // operator for OpBinary and OpUnary
	Type  ast.Type         // constant type for OpConst
	Dest  string
	X     string
	Y     string
	Args  []string
	Label string
	Fn    string
	Pos   ast.Pos
}

type Param struct {
	Slot string
	Type ast.Type
}

type Function struct {
	Name   string
	Params []Param
	Ret    ast.Type
	Instrs []Instr
}

type Program struct {
	Main  *Function
	Funcs []*Function
}

func slot(name string, id int) string {
	return fmt.Sprintf("%s#%d", name, id)
}

func opText(t tokenx.TokenType) string {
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

func (in Instr) String() string {
	switch in.Op {
	case OpConst:
		return fmt.Sprintf("%s = %s", in.Dest, in.X)
	case OpCopy:
		return fmt.Sprintf("%s = %s", in.Dest, in.X)
	case OpBinary:
		return fmt.Sprintf("%s = %s %s %s", in.Dest, in.X, opText(in.Tok), in.Y)
	case OpUnary:
		return fmt.Sprintf("%s = %s%s", in.Dest, opText(in.Tok), in.X)
	case OpConvert:
		return fmt.Sprintf("%s = real(%s)", in.Dest, in.X)
	case OpPrint:
		return fmt.Sprintf("print %s", in.X)
	case OpLabel:
		return in.Label + ":"
	case OpJump:
		return "goto " + in.Label
	case OpJumpIfFalse:
		return fmt.Sprintf("if_false %s goto %s", in.X, in.Label)
	case OpCall:
		return fmt.Sprintf("%s = call %s(%s)", in.Dest, in.Fn, strings.Join(in.Args, ", "))
	case OpReturn:
		if in.X == "" {
			return "return"
		}
		return "return " + in.X
	}
	return "?"
}

func (f *Function) write(b *strings.Builder) {
	fmt.Fprintf(b, "func %s(", f.Name)
	for i, param := range f.Params {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(b, "%s: %s", param.Slot, param.Type)
	}
	if f.Ret != ast.Invalid {
		fmt.Fprintf(b, ") -> %s:\n", f.Ret)
	} else {
		b.WriteString("):\n")
	}
	for _, in := range f.Instrs {
		if in.Op != OpLabel {
			b.WriteString("  ")
		}
		b.WriteString(in.String())
		b.WriteString("\n")
	}
}

// String prints a deterministic listing: main first, then the declared
// functions in source order.
func (p *Program) String() string {
	var b strings.Builder
	p.Main.write(&b)
	for _, f := range p.Funcs {
		b.WriteString("\n")
		f.write(&b)
	}
	return b.String()
}

type lowerer struct {
	checked *sema.Checker
	fn      *Function
	ret     ast.Type
	tempN   int
	labelN  int
}

func (l *lowerer) emit(in Instr) {
	l.fn.Instrs = append(l.fn.Instrs, in)
}

func (l *lowerer) temp() string {
	l.tempN++
	return fmt.Sprintf("t%d", l.tempN)
}

func (l *lowerer) label() string {
	l.labelN++
	return fmt.Sprintf("L%d", l.labelN)
}

func exprType(c *sema.Checker, e ast.Expr) ast.Type {
	if e == nil {
		return ast.Invalid
	}
	if t, ok := c.Types[e]; ok {
		return t
	}
	return ast.Invalid
}

func (l *lowerer) convert(operand string, from, to ast.Type, p ast.Pos) string {
	if from == ast.Int && to == ast.Real {
		t := l.temp()
		l.emit(Instr{Op: OpConvert, Dest: t, X: operand, Pos: p})
		return t
	}
	return operand
}

func (l *lowerer) lowerExpr(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.IntLit:
		t := l.temp()
		l.emit(Instr{Op: OpConst, Type: ast.Int, Dest: t, X: strconv.FormatInt(e.Value, 10), Pos: e.Pos})
		return t
	case *ast.RealLit:
		t := l.temp()
		l.emit(Instr{Op: OpConst, Type: ast.Real, Dest: t, X: strconv.FormatFloat(e.Value, 'g', -1, 64), Pos: e.Pos})
		return t
	case *ast.StringLit:
		t := l.temp()
		l.emit(Instr{Op: OpConst, Type: ast.String, Dest: t, X: strconv.Quote(e.Value), Pos: e.Pos})
		return t
	case *ast.BoolLit:
		t := l.temp()
		l.emit(Instr{Op: OpConst, Type: ast.Bool, Dest: t, X: strconv.FormatBool(e.Value), Pos: e.Pos})
		return t
	case *ast.Ident:
		sym := l.checked.Resolved[e]
		if sym == nil {
			return ""
		}
		t := l.temp()
		l.emit(Instr{Op: OpCopy, Dest: t, X: slot(sym.Name, sym.Slot), Pos: e.Pos})
		return t
	case *ast.Unary:
		x := l.lowerExpr(e.X)
		t := l.temp()
		l.emit(Instr{Op: OpUnary, Tok: e.Op, Dest: t, X: x, Pos: e.Pos})
		return t
	case *ast.Binary:
		return l.lowerBinary(e)
	case *ast.Call:
		args := make([]string, len(e.Args))
		for i, a := range e.Args {
			args[i] = l.lowerExpr(a)
		}
		if sig := l.checked.LookupFunc(e.Name); sig != nil {
			for i := range args {
				if i < len(sig.Params) {
					args[i] = l.convert(args[i], exprType(l.checked, e.Args[i]), sig.Params[i].Type, e.Args[i].Position())
				}
			}
		}
		t := l.temp()
		l.emit(Instr{Op: OpCall, Dest: t, Args: args, Fn: e.Name, Pos: e.Pos})
		return t
	}
	return ""
}

func (l *lowerer) lowerBinary(e *ast.Binary) string {
	// Logical operators are lowered with branches so the right side only
	// runs when it has to.
	switch e.Op {
	case tokenx.AND:
		x := l.lowerExpr(e.X)
		t := l.temp()
		l.emit(Instr{Op: OpCopy, Dest: t, X: x})
		end := l.label()
		l.emit(Instr{Op: OpJumpIfFalse, X: t, Label: end, Pos: e.Pos})
		y := l.lowerExpr(e.Y)
		l.emit(Instr{Op: OpCopy, Dest: t, X: y})
		l.emit(Instr{Op: OpLabel, Label: end})
		return t
	case tokenx.OR:
		x := l.lowerExpr(e.X)
		t := l.temp()
		l.emit(Instr{Op: OpCopy, Dest: t, X: x})
		eval := l.label()
		end := l.label()
		l.emit(Instr{Op: OpJumpIfFalse, X: t, Label: eval, Pos: e.Pos})
		l.emit(Instr{Op: OpJump, Label: end})
		l.emit(Instr{Op: OpLabel, Label: eval})
		y := l.lowerExpr(e.Y)
		l.emit(Instr{Op: OpCopy, Dest: t, X: y})
		l.emit(Instr{Op: OpLabel, Label: end})
		return t
	}

	x := l.lowerExpr(e.X)
	y := l.lowerExpr(e.Y)
	t := l.temp()
	l.emit(Instr{Op: OpBinary, Tok: e.Op, Dest: t, X: x, Y: y, Pos: e.Pos})
	return t
}

func (l *lowerer) lowerStmt(s ast.Stmt) {
	switch s := s.(type) {
	case nil:
		return
	case *ast.VarDecl:
		if s.Value == nil {
			return
		}
		v := l.lowerExpr(s.Value)
		l.emit(Instr{Op: OpCopy, Dest: slot(s.Name, s.Slot), X: v, Pos: s.Pos})
	case *ast.Assign:
		v := l.lowerExpr(s.Value)
		sym := l.checked.Resolved[s.Target]
		if sym == nil {
			return
		}
		v = l.convert(v, exprType(l.checked, s.Value), sym.Type, s.Pos)
		l.emit(Instr{Op: OpCopy, Dest: slot(sym.Name, sym.Slot), X: v, Pos: s.Pos})
	case *ast.Block:
		for _, inner := range s.Stmts {
			l.lowerStmt(inner)
		}
	case *ast.If:
		cond := l.lowerExpr(s.Cond)
		if s.Else != nil {
			elseLabel := l.label()
			endLabel := l.label()
			l.emit(Instr{Op: OpJumpIfFalse, X: cond, Label: elseLabel, Pos: s.Pos})
			l.lowerStmt(s.Then)
			l.emit(Instr{Op: OpJump, Label: endLabel})
			l.emit(Instr{Op: OpLabel, Label: elseLabel})
			l.lowerStmt(s.Else)
			l.emit(Instr{Op: OpLabel, Label: endLabel})
		} else {
			endLabel := l.label()
			l.emit(Instr{Op: OpJumpIfFalse, X: cond, Label: endLabel, Pos: s.Pos})
			l.lowerStmt(s.Then)
			l.emit(Instr{Op: OpLabel, Label: endLabel})
		}
	case *ast.While:
		startLabel := l.label()
		endLabel := l.label()
		l.emit(Instr{Op: OpLabel, Label: startLabel})
		cond := l.lowerExpr(s.Cond)
		l.emit(Instr{Op: OpJumpIfFalse, X: cond, Label: endLabel, Pos: s.Pos})
		l.lowerStmt(s.Body)
		l.emit(Instr{Op: OpJump, Label: startLabel})
		l.emit(Instr{Op: OpLabel, Label: endLabel})
	case *ast.Print:
		v := l.lowerExpr(s.Value)
		l.emit(Instr{Op: OpPrint, X: v, Pos: s.Pos})
	case *ast.ExprStmt:
		l.lowerExpr(s.X)
	case *ast.Return:
		v := l.lowerExpr(s.Value)
		if s.Value != nil {
			v = l.convert(v, exprType(l.checked, s.Value), l.ret, s.Pos)
		}
		l.emit(Instr{Op: OpReturn, X: v, Pos: s.Pos})
	}
}

func (l *lowerer) lowerFunc(fn *ast.FuncDecl) *Function {
	f := &Function{Name: fn.Name, Ret: fn.ReturnType}
	for _, param := range fn.Params {
		f.Params = append(f.Params, Param{Slot: slot(param.Name, param.Slot), Type: param.Type})
	}
	sub := &lowerer{checked: l.checked, fn: f, ret: fn.ReturnType}
	for _, s := range fn.Body.Stmts {
		sub.lowerStmt(s)
	}
	return f
}

// Lower turns a checked program into IR. Main holds the top-level statements.
func Lower(stmts []ast.Stmt, checked *sema.Checker) *Program {
	prog := &Program{}
	mainFn := &Function{Name: "main", Ret: ast.Invalid}
	l := &lowerer{checked: checked, fn: mainFn, ret: ast.Invalid}
	for _, s := range stmts {
		if fn, ok := s.(*ast.FuncDecl); ok {
			prog.Funcs = append(prog.Funcs, l.lowerFunc(fn))
			continue
		}
		l.lowerStmt(s)
	}
	prog.Main = mainFn
	return prog
}
