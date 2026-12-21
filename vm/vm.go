// Package vm executes IR directly with a program counter and one value
// frame per call.
package vm

import (
	"compiler/ast"
	"compiler/interp"
	"compiler/ir"
	"compiler/tokenx"
	"fmt"
	"io"
	"strconv"
)

type VM struct {
	prog  *ir.Program
	out   io.Writer
	funcs map[string]*ir.Function
}

func New(prog *ir.Program, out io.Writer) *VM {
	m := &VM{prog: prog, out: out, funcs: map[string]*ir.Function{}}
	for _, f := range prog.Funcs {
		m.funcs[f.Name] = f
	}
	return m
}

// Run executes main and returns at most one runtime diagnostic.
func (m *VM) Run() []tokenx.Diagnostic {
	if _, d := m.exec(m.prog.Main, nil); d != nil {
		return []tokenx.Diagnostic{*d}
	}
	return nil
}

func runtimeError(in ir.Instr, format string, args ...any) *tokenx.Diagnostic {
	return &tokenx.Diagnostic{Line: in.Pos.Line, Col: in.Pos.Col, Msg: fmt.Sprintf(format, args...)}
}

func parseConst(in ir.Instr) interp.Value {
	switch in.Type {
	case ast.Int:
		n, _ := strconv.ParseInt(in.X, 10, 64)
		return interp.IntVal(n)
	case ast.Real:
		f, _ := strconv.ParseFloat(in.X, 64)
		return interp.RealVal(f)
	case ast.String:
		s, _ := strconv.Unquote(in.X)
		return interp.StrVal(s)
	case ast.Bool:
		return interp.BoolVal(in.X == "true")
	}
	return interp.Value{}
}

func (m *VM) exec(fn *ir.Function, args []interp.Value) (interp.Value, *tokenx.Diagnostic) {
	values := map[string]interp.Value{}
	for i, param := range fn.Params {
		if i >= len(args) {
			break
		}
		v := args[i]
		if param.Type == ast.Real && v.Type == ast.Int {
			v = interp.RealVal(float64(v.Int))
		}
		values[param.Slot] = v
	}

	labels := map[string]int{}
	for pc, in := range fn.Instrs {
		if in.Op == ir.OpLabel {
			labels[in.Label] = pc
		}
	}

	pc := 0
	for pc < len(fn.Instrs) {
		in := fn.Instrs[pc]
		switch in.Op {
		case ir.OpLabel:
			pc++
		case ir.OpConst:
			values[in.Dest] = parseConst(in)
			pc++
		case ir.OpCopy:
			values[in.Dest] = values[in.X]
			pc++
		case ir.OpUnary:
			x := values[in.X]
			if in.Tok == tokenx.MINUS {
				if x.Type == ast.Real {
					values[in.Dest] = interp.RealVal(-x.Real)
				} else {
					values[in.Dest] = interp.IntVal(-x.Int)
				}
			} else {
				values[in.Dest] = interp.BoolVal(!x.Bool)
			}
			pc++
		case ir.OpBinary:
			x, y := values[in.X], values[in.Y]
			switch in.Tok {
			case tokenx.LT, tokenx.GT, tokenx.LTE, tokenx.GTE:
				values[in.Dest] = interp.Compare(in.Tok, x, y)
			case tokenx.EQ, tokenx.NOT_EQ:
				eq := interp.Equal(x, y)
				if in.Tok == tokenx.NOT_EQ {
					eq = !eq
				}
				values[in.Dest] = interp.BoolVal(eq)
			default:
				v, ok := interp.Arith(in.Tok, x, y)
				if !ok {
					return interp.Value{}, runtimeError(in, "division by zero")
				}
				values[in.Dest] = v
			}
			pc++
		case ir.OpConvert:
			v := values[in.X]
			values[in.Dest] = interp.RealVal(float64(v.Int))
			pc++
		case ir.OpPrint:
			fmt.Fprintln(m.out, values[in.X].String())
			pc++
		case ir.OpJump:
			pc = labels[in.Label]
		case ir.OpJumpIfFalse:
			if !values[in.X].Bool {
				pc = labels[in.Label]
			} else {
				pc++
			}
		case ir.OpCall:
			callee := m.funcs[in.Fn]
			if callee == nil {
				return interp.Value{}, runtimeError(in, "unknown function %q", in.Fn)
			}
			callArgs := make([]interp.Value, len(in.Args))
			for i, a := range in.Args {
				callArgs[i] = values[a]
			}
			res, d := m.exec(callee, callArgs)
			if d != nil {
				return interp.Value{}, d
			}
			values[in.Dest] = res
			pc++
		case ir.OpReturn:
			if in.X == "" {
				return interp.Value{}, nil
			}
			return values[in.X], nil
		}
	}
	return interp.Value{}, nil
}
