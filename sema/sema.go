package sema

import (
	"compiler/ast"
	"compiler/tokenx"
	"fmt"
)

// Symbol is one declaration. Slot is unique per declaration so later
// stages can keep shadowed variables apart.
type Symbol struct {
	Name string
	Type ast.Type
	Pos  ast.Pos
	Slot int
}

// FuncSig is a function's checked signature.
type FuncSig struct {
	Name   string
	Params []ast.Param
	Return ast.Type
	Pos    ast.Pos
}

type Checker struct {
	scopes   []map[string]*Symbol
	nextSlot int

	funcs       map[string]*FuncSig
	currentFunc *FuncSig
	inFunction  bool

	// Resolved maps every identifier use to its declaration.
	Resolved map[*ast.Ident]*Symbol
	// Types holds the inferred type of every expression.
	Types map[ast.Expr]ast.Type

	errors []tokenx.Diagnostic
}

func Check(stmts []ast.Stmt) (*Checker, []tokenx.Diagnostic) {
	c := &Checker{
		Resolved: map[*ast.Ident]*Symbol{},
		Types:    map[ast.Expr]ast.Type{},
		funcs:    map[string]*FuncSig{},
	}

	// Signatures first, so calls work in any order.
	for _, s := range stmts {
		if fn, ok := s.(*ast.FuncDecl); ok {
			c.declareFunc(fn)
		}
	}

	c.pushScope()
	for _, s := range stmts {
		if fn, ok := s.(*ast.FuncDecl); ok {
			c.checkFuncBody(fn)
			continue
		}
		c.checkStmt(s)
	}
	c.popScope()
	return c, c.errors
}

// LookupFunc returns a checked signature, or nil if no such function exists.
func (c *Checker) LookupFunc(name string) *FuncSig {
	return c.funcs[name]
}

func (c *Checker) declareFunc(fn *ast.FuncDecl) {
	if _, exists := c.funcs[fn.Name]; exists {
		c.errorf(fn.Pos, "duplicate function %q", fn.Name)
		return
	}
	c.funcs[fn.Name] = &FuncSig{Name: fn.Name, Params: fn.Params, Return: fn.ReturnType, Pos: fn.Pos}
}

// checkFuncBody checks a function in isolation: it can see the function
// signatures, its parameters and its own locals, nothing else.
func (c *Checker) checkFuncBody(fn *ast.FuncDecl) {
	sig := c.funcs[fn.Name]
	if sig == nil || sig.Pos != fn.Pos {
		sig = &FuncSig{Name: fn.Name, Params: fn.Params, Return: fn.ReturnType, Pos: fn.Pos}
	}

	savedScopes := c.scopes
	savedFunc := c.currentFunc
	savedInFunc := c.inFunction

	c.scopes = nil
	c.pushScope()
	seen := map[string]bool{}
	for i := range fn.Params {
		param := &fn.Params[i]
		if seen[param.Name] {
			c.errorf(param.Pos, "duplicate parameter %q", param.Name)
			continue
		}
		seen[param.Name] = true
		sym := &Symbol{Name: param.Name, Type: param.Type, Pos: param.Pos, Slot: c.nextSlot}
		param.Slot = sym.Slot
		c.scopes[0][param.Name] = sym
		c.nextSlot++
	}
	c.currentFunc = sig
	c.inFunction = true

	for _, s := range fn.Body.Stmts {
		c.checkStmt(s)
	}
	if !blockReturns(fn.Body) {
		c.errorf(fn.Pos, "missing return in function %q", fn.Name)
	}

	c.currentFunc = savedFunc
	c.inFunction = savedInFunc
	c.scopes = savedScopes
}

// blockReturns reports whether a block is guaranteed to return, being
// conservative about loops.
func blockReturns(b *ast.Block) bool {
	for _, s := range b.Stmts {
		if stmtReturns(s) {
			return true
		}
	}
	return false
}

func stmtReturns(s ast.Stmt) bool {
	switch s := s.(type) {
	case *ast.Return:
		return true
	case *ast.Block:
		return blockReturns(s)
	case *ast.If:
		return s.Else != nil && blockReturns(s.Then) && blockReturns(s.Else)
	}
	return false
}

func (c *Checker) pushScope() {
	c.scopes = append(c.scopes, map[string]*Symbol{})
}

func (c *Checker) popScope() {
	c.scopes = c.scopes[:len(c.scopes)-1]
}

func (c *Checker) lookup(name string) *Symbol {
	for i := len(c.scopes) - 1; i >= 0; i-- {
		if sym, ok := c.scopes[i][name]; ok {
			return sym
		}
	}
	return nil
}

func (c *Checker) errorf(p ast.Pos, format string, args ...any) {
	c.errors = append(c.errors, tokenx.Diagnostic{
		Line: p.Line,
		Col:  p.Col,
		Msg:  fmt.Sprintf(format, args...),
	})
}

func (c *Checker) declare(name string, typ ast.Type, p ast.Pos) *Symbol {
	scope := c.scopes[len(c.scopes)-1]
	if _, exists := scope[name]; exists {
		c.errorf(p, "duplicate declaration of %q", name)
		return nil
	}
	sym := &Symbol{Name: name, Type: typ, Pos: p, Slot: c.nextSlot}
	scope[name] = sym
	c.nextSlot++
	return sym
}

func isNumber(t ast.Type) bool {
	return t == ast.Int || t == ast.Real
}

func numericResult(a, b ast.Type) ast.Type {
	if a == ast.Real || b == ast.Real {
		return ast.Real
	}
	return ast.Int
}

func assignable(from, to ast.Type) bool {
	if to == ast.Invalid || from == ast.Invalid {
		// An earlier error already explains this operand.
		return true
	}
	return from == to || (from == ast.Int && to == ast.Real)
}

func (c *Checker) checkExpr(e ast.Expr) ast.Type {
	t := c.inferExpr(e)
	if e != nil {
		c.Types[e] = t
	}
	return t
}

func (c *Checker) inferExpr(e ast.Expr) ast.Type {
	switch e := e.(type) {
	case nil:
		return ast.Invalid
	case *ast.IntLit:
		return ast.Int
	case *ast.RealLit:
		return ast.Real
	case *ast.StringLit:
		return ast.String
	case *ast.BoolLit:
		return ast.Bool
	case *ast.Ident:
		sym := c.lookup(e.Name)
		if sym == nil {
			c.errorf(e.Pos, "undeclared variable %q", e.Name)
			return ast.Invalid
		}
		c.Resolved[e] = sym
		return sym.Type
	case *ast.Unary:
		x := c.checkExpr(e.X)
		if x == ast.Invalid {
			return ast.Invalid
		}
		switch e.Op {
		case tokenx.MINUS:
			if !isNumber(x) {
				c.errorf(e.Pos, "unary - requires a number, got %s", x)
				return ast.Invalid
			}
			return x
		case tokenx.BANG:
			if x != ast.Bool {
				c.errorf(e.Pos, "unary ! requires a bool, got %s", x)
				return ast.Invalid
			}
			return ast.Bool
		}
		c.errorf(e.Pos, "unsupported unary operator %s", e.Op)
		return ast.Invalid
	case *ast.Call:
		sig := c.funcs[e.Name]
		if sig == nil {
			c.errorf(e.Pos, "unknown function %q", e.Name)
			for _, a := range e.Args {
				c.checkExpr(a)
			}
			return ast.Invalid
		}
		if len(e.Args) != len(sig.Params) {
			c.errorf(e.Pos, "function %q expects %d arguments, got %d", e.Name, len(sig.Params), len(e.Args))
		}
		for i, a := range e.Args {
			at := c.checkExpr(a)
			if i < len(sig.Params) && !assignable(at, sig.Params[i].Type) {
				c.errorf(a.Position(), "cannot pass %s to parameter %q of %q (want %s)",
					at, sig.Params[i].Name, e.Name, sig.Params[i].Type)
			}
		}
		return sig.Return
	case *ast.Binary:
		x := c.checkExpr(e.X)
		y := c.checkExpr(e.Y)
		if x == ast.Invalid || y == ast.Invalid {
			return ast.Invalid
		}
		switch e.Op {
		case tokenx.PLUS:
			if x == ast.String && y == ast.String {
				return ast.String
			}
			if isNumber(x) && isNumber(y) {
				return numericResult(x, y)
			}
			c.errorf(e.Pos, "invalid operands for +: %s and %s", x, y)
			return ast.Invalid
		case tokenx.MINUS, tokenx.ASTERISK, tokenx.SLASH:
			if isNumber(x) && isNumber(y) {
				return numericResult(x, y)
			}
			c.errorf(e.Pos, "invalid operands for %s: %s and %s", opText(e.Op), x, y)
			return ast.Invalid
		case tokenx.LT, tokenx.GT, tokenx.LTE, tokenx.GTE:
			if isNumber(x) && isNumber(y) {
				return ast.Bool
			}
			c.errorf(e.Pos, "invalid operands for %s: %s and %s", opText(e.Op), x, y)
			return ast.Invalid
		case tokenx.EQ, tokenx.NOT_EQ:
			if x == y || (isNumber(x) && isNumber(y)) {
				return ast.Bool
			}
			c.errorf(e.Pos, "invalid operands for %s: %s and %s", opText(e.Op), x, y)
			return ast.Invalid
		case tokenx.AND, tokenx.OR:
			if x == ast.Bool && y == ast.Bool {
				return ast.Bool
			}
			c.errorf(e.Pos, "invalid operands for %s: %s and %s", opText(e.Op), x, y)
			return ast.Invalid
		}
		c.errorf(e.Pos, "unsupported operator %s", e.Op)
		return ast.Invalid
	}
	return ast.Invalid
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
	case tokenx.LT:
		return "<"
	case tokenx.GT:
		return ">"
	case tokenx.LTE:
		return "<="
	case tokenx.GTE:
		return ">="
	case tokenx.EQ:
		return "=="
	case tokenx.NOT_EQ:
		return "!="
	case tokenx.AND:
		return "&&"
	case tokenx.OR:
		return "||"
	}
	return string(t)
}

func (c *Checker) checkCondition(e ast.Expr) {
	t := c.checkExpr(e)
	if t != ast.Invalid && t != ast.Bool {
		c.errorf(e.Position(), "condition must be bool, got %s", t)
	}
}

func (c *Checker) checkStmt(s ast.Stmt) {
	switch s := s.(type) {
	case *ast.VarDecl:
		// The initializer cannot see the name being declared.
		typ := c.checkExpr(s.Value)
		if sym := c.declare(s.Name, typ, s.Pos); sym != nil {
			s.Slot = sym.Slot
		}
	case *ast.Assign:
		value := c.checkExpr(s.Value)
		sym := c.lookup(s.Target.Name)
		if sym == nil {
			c.errorf(s.Target.Pos, "undeclared variable %q", s.Target.Name)
			return
		}
		c.Resolved[s.Target] = sym
		if !assignable(value, sym.Type) {
			c.errorf(s.Target.Pos, "cannot assign %s to %s", value, sym.Type)
		}
	case *ast.Block:
		c.pushScope()
		for _, inner := range s.Stmts {
			c.checkStmt(inner)
		}
		c.popScope()
	case *ast.If:
		c.checkCondition(s.Cond)
		c.checkStmt(s.Then)
		if s.Else != nil {
			c.checkStmt(s.Else)
		}
	case *ast.While:
		c.checkCondition(s.Cond)
		c.checkStmt(s.Body)
	case *ast.Print:
		c.checkExpr(s.Value)
	case *ast.ExprStmt:
		c.checkExpr(s.X)
	case *ast.Return:
		if !c.inFunction || c.currentFunc == nil {
			c.errorf(s.Pos, "return outside a function")
			return
		}
		t := c.checkExpr(s.Value)
		if !assignable(t, c.currentFunc.Return) {
			where := s.Pos
			if s.Value != nil {
				where = s.Value.Position()
			}
			c.errorf(where, "cannot return %s from function returning %s", t, c.currentFunc.Return)
		}
	case *ast.FuncDecl:
		c.errorf(s.Pos, "function declarations must be at top level")
	}
}
