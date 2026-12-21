package interp

import (
	"compiler/ast"
	"compiler/tokenx"
	"fmt"
	"io"
	"strconv"
)

// Value is a runtime value. Type says which field is meaningful.
type Value struct {
	Type ast.Type
	Int  int64
	Real float64
	Str  string
	Bool bool
}

func IntVal(n int64) Value    { return Value{Type: ast.Int, Int: n} }
func RealVal(f float64) Value { return Value{Type: ast.Real, Real: f} }
func StrVal(s string) Value   { return Value{Type: ast.String, Str: s} }
func BoolVal(b bool) Value    { return Value{Type: ast.Bool, Bool: b} }

func (v Value) String() string {
	switch v.Type {
	case ast.Int:
		return strconv.FormatInt(v.Int, 10)
	case ast.Real:
		return strconv.FormatFloat(v.Real, 'g', -1, 64)
	case ast.String:
		return v.Str
	case ast.Bool:
		if v.Bool {
			return "true"
		}
		return "false"
	}
	return "<invalid>"
}

func (v Value) asReal() float64 {
	if v.Type == ast.Int {
		return float64(v.Int)
	}
	return v.Real
}

type scope map[string]Value

// Interp executes a checked AST.
type Interp struct {
	out    io.Writer
	scopes []scope
	funcs  map[string]*ast.FuncDecl
	ret    *Value // set by a return statement, propagated by blocks and loops
}

func New(out io.Writer) *Interp {
	return &Interp{out: out}
}

// Run executes the program. Execution stops at the first runtime error;
// output written before it stays written. It returns at most one diagnostic.
func (in *Interp) Run(stmts []ast.Stmt) []tokenx.Diagnostic {
	in.scopes = []scope{{}}
	in.funcs = map[string]*ast.FuncDecl{}
	for _, s := range stmts {
		if fn, ok := s.(*ast.FuncDecl); ok {
			in.funcs[fn.Name] = fn
		}
	}
	for _, s := range stmts {
		if d := in.execStmt(s); d != nil {
			return []tokenx.Diagnostic{*d}
		}
		if in.ret != nil {
			break
		}
	}
	return nil
}

func (in *Interp) push() { in.scopes = append(in.scopes, scope{}) }
func (in *Interp) pop()  { in.scopes = in.scopes[:len(in.scopes)-1] }

func (in *Interp) lookup(name string) (Value, scope, bool) {
	for i := len(in.scopes) - 1; i >= 0; i-- {
		if v, ok := in.scopes[i][name]; ok {
			return v, in.scopes[i], true
		}
	}
	return Value{}, nil, false
}

func diag(p ast.Pos, format string, args ...any) *tokenx.Diagnostic {
	return &tokenx.Diagnostic{Line: p.Line, Col: p.Col, Msg: fmt.Sprintf(format, args...)}
}

func (in *Interp) execStmt(s ast.Stmt) *tokenx.Diagnostic {
	switch s := s.(type) {
	case nil:
		return nil
	case *ast.VarDecl:
		v, d := in.eval(s.Value)
		if d != nil {
			return d
		}
		in.scopes[len(in.scopes)-1][s.Name] = v
	case *ast.Assign:
		v, d := in.eval(s.Value)
		if d != nil {
			return d
		}
		old, target, ok := in.lookup(s.Target.Name)
		if !ok {
			return diag(s.Target.Pos, "undeclared variable %q", s.Target.Name)
		}
		if old.Type == ast.Real && v.Type == ast.Int {
			v = RealVal(float64(v.Int))
		}
		target[s.Target.Name] = v
	case *ast.Block:
		in.push()
		for _, inner := range s.Stmts {
			if d := in.execStmt(inner); d != nil {
				in.pop()
				return d
			}
			if in.ret != nil {
				break
			}
		}
		in.pop()
	case *ast.If:
		cond, d := in.eval(s.Cond)
		if d != nil {
			return d
		}
		if cond.Bool {
			return in.execStmt(s.Then)
		}
		if s.Else != nil {
			return in.execStmt(s.Else)
		}
	case *ast.While:
		for {
			cond, d := in.eval(s.Cond)
			if d != nil {
				return d
			}
			if !cond.Bool {
				return nil
			}
			if d := in.execStmt(s.Body); d != nil {
				return d
			}
			if in.ret != nil {
				return nil
			}
		}
	case *ast.Print:
		v, d := in.eval(s.Value)
		if d != nil {
			return d
		}
		fmt.Fprintln(in.out, v.String())
	case *ast.ExprStmt:
		_, d := in.eval(s.X)
		return d
	case *ast.Return:
		v, d := in.eval(s.Value)
		if d != nil {
			return d
		}
		in.ret = &v
	case *ast.FuncDecl:
		// Collected in Run.
	}
	return nil
}

func (in *Interp) eval(e ast.Expr) (Value, *tokenx.Diagnostic) {
	switch e := e.(type) {
	case *ast.IntLit:
		return IntVal(e.Value), nil
	case *ast.RealLit:
		return RealVal(e.Value), nil
	case *ast.StringLit:
		return StrVal(e.Value), nil
	case *ast.BoolLit:
		return BoolVal(e.Value), nil
	case *ast.Ident:
		v, _, ok := in.lookup(e.Name)
		if !ok {
			return Value{}, diag(e.Pos, "undeclared variable %q", e.Name)
		}
		return v, nil
	case *ast.Unary:
		x, d := in.eval(e.X)
		if d != nil {
			return Value{}, d
		}
		switch e.Op {
		case tokenx.MINUS:
			if x.Type == ast.Real {
				return RealVal(-x.Real), nil
			}
			return IntVal(-x.Int), nil
		case tokenx.BANG:
			return BoolVal(!x.Bool), nil
		}
		return Value{}, diag(e.Pos, "unsupported unary operator %s", e.Op)
	case *ast.Binary:
		return in.evalBinary(e)
	case *ast.Call:
		return in.call(e)
	}
	return Value{}, nil
}

// call runs a function in a fresh frame. The caller's scopes and pending
// return are saved and restored, so recursion keeps caller temporaries.
func (in *Interp) call(e *ast.Call) (Value, *tokenx.Diagnostic) {
	fn, ok := in.funcs[e.Name]
	if !ok {
		return Value{}, diag(e.Pos, "unknown function %q", e.Name)
	}

	args := make([]Value, len(e.Args))
	for i, a := range e.Args {
		v, d := in.eval(a)
		if d != nil {
			return Value{}, d
		}
		args[i] = v
	}

	frame := scope{}
	for i, param := range fn.Params {
		if i >= len(args) {
			break
		}
		v := args[i]
		if param.Type == ast.Real && v.Type == ast.Int {
			v = RealVal(float64(v.Int))
		}
		frame[param.Name] = v
	}

	savedScopes, savedRet := in.scopes, in.ret
	in.scopes = []scope{frame}
	in.ret = nil

	var runtimeDiag *tokenx.Diagnostic
	for _, s := range fn.Body.Stmts {
		if runtimeDiag = in.execStmt(s); runtimeDiag != nil {
			break
		}
		if in.ret != nil {
			break
		}
	}

	var result Value
	if in.ret != nil {
		result = *in.ret
	} else {
		result = Value{Type: ast.Invalid}
	}

	in.scopes, in.ret = savedScopes, savedRet
	if runtimeDiag != nil {
		return Value{}, runtimeDiag
	}
	if fn.ReturnType == ast.Real && result.Type == ast.Int {
		result = RealVal(float64(result.Int))
	}
	return result, nil
}

func (in *Interp) evalBinary(e *ast.Binary) (Value, *tokenx.Diagnostic) {
	x, d := in.eval(e.X)
	if d != nil {
		return Value{}, d
	}

	// Logical operators short-circuit before the right side runs.
	switch e.Op {
	case tokenx.AND:
		if !x.Bool {
			return BoolVal(false), nil
		}
		y, d := in.eval(e.Y)
		if d != nil {
			return Value{}, d
		}
		return BoolVal(y.Bool), nil
	case tokenx.OR:
		if x.Bool {
			return BoolVal(true), nil
		}
		y, d := in.eval(e.Y)
		if d != nil {
			return Value{}, d
		}
		return BoolVal(y.Bool), nil
	}

	y, d := in.eval(e.Y)
	if d != nil {
		return Value{}, d
	}

	switch e.Op {
	case tokenx.PLUS, tokenx.MINUS, tokenx.ASTERISK, tokenx.SLASH:
		v, ok := Arith(e.Op, x, y)
		if !ok {
			return Value{}, diag(e.Pos, "division by zero")
		}
		return v, nil
	case tokenx.LT, tokenx.GT, tokenx.LTE, tokenx.GTE:
		return Compare(e.Op, x, y), nil
	case tokenx.EQ, tokenx.NOT_EQ:
		eq := Equal(x, y)
		if e.Op == tokenx.NOT_EQ {
			eq = !eq
		}
		return BoolVal(eq), nil
	}
	return Value{}, diag(e.Pos, "unsupported operator %s", e.Op)
}

// Arith applies a numeric operator, or + on two strings. ok is false
// when the divisor is zero.
func Arith(op tokenx.TokenType, x, y Value) (Value, bool) {
	if op == tokenx.SLASH {
		zero := (y.Type == ast.Int && y.Int == 0) || (y.Type == ast.Real && y.Real == 0)
		if zero {
			return Value{}, false
		}
	}
	if op == tokenx.PLUS && x.Type == ast.String && y.Type == ast.String {
		return StrVal(x.Str + y.Str), true
	}
	if x.Type == ast.Real || y.Type == ast.Real {
		a, b := x.asReal(), y.asReal()
		switch op {
		case tokenx.PLUS:
			return RealVal(a + b), true
		case tokenx.MINUS:
			return RealVal(a - b), true
		case tokenx.ASTERISK:
			return RealVal(a * b), true
		case tokenx.SLASH:
			return RealVal(a / b), true
		}
	}
	switch op {
	case tokenx.PLUS:
		return IntVal(x.Int + y.Int), true
	case tokenx.MINUS:
		return IntVal(x.Int - y.Int), true
	case tokenx.ASTERISK:
		return IntVal(x.Int * y.Int), true
	case tokenx.SLASH:
		return IntVal(x.Int / y.Int), true
	}
	return Value{}, true
}

// Compare applies a relational operator.
func Compare(op tokenx.TokenType, x, y Value) Value {
	var cmp int
	if x.Type == ast.Int && y.Type == ast.Int {
		switch {
		case x.Int < y.Int:
			cmp = -1
		case x.Int > y.Int:
			cmp = 1
		}
	} else {
		a, b := x.asReal(), y.asReal()
		switch {
		case a < b:
			cmp = -1
		case a > b:
			cmp = 1
		}
	}
	switch op {
	case tokenx.LT:
		return BoolVal(cmp < 0)
	case tokenx.GT:
		return BoolVal(cmp > 0)
	case tokenx.LTE:
		return BoolVal(cmp <= 0)
	case tokenx.GTE:
		return BoolVal(cmp >= 0)
	}
	return BoolVal(false)
}

// Equal compares two values, mixing int and real numerically.
func Equal(x, y Value) bool {
	if x.Type == ast.Int && y.Type == ast.Int {
		return x.Int == y.Int
	}
	if x.Type != y.Type {
		return x.asReal() == y.asReal()
	}
	switch x.Type {
	case ast.Real:
		return x.Real == y.Real
	case ast.String:
		return x.Str == y.Str
	case ast.Bool:
		return x.Bool == y.Bool
	}
	return false
}
