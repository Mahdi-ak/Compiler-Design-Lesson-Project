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

type Checker struct {
	scopes   []map[string]*Symbol
	nextSlot int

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
	}
	c.pushScope()
	for _, s := range stmts {
		c.checkStmt(s)
	}
	c.popScope()
	return c, c.errors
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

func (c *Checker) declare(name string, typ ast.Type, p ast.Pos) {
	scope := c.scopes[len(c.scopes)-1]
	if _, exists := scope[name]; exists {
		c.errorf(p, "duplicate declaration of %q", name)
		return
	}
	scope[name] = &Symbol{Name: name, Type: typ, Pos: p, Slot: c.nextSlot}
	c.nextSlot++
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
		c.declare(s.Name, typ, s.Pos)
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
	}
}
