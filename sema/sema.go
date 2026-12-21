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
	Pos  ast.Pos
	Slot int
}

type Checker struct {
	scopes   []map[string]*Symbol
	nextSlot int

	// Resolved maps every identifier use to its declaration.
	Resolved map[*ast.Ident]*Symbol

	errors []tokenx.Diagnostic
}

func Check(stmts []ast.Stmt) (*Checker, []tokenx.Diagnostic) {
	c := &Checker{Resolved: map[*ast.Ident]*Symbol{}}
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

func (c *Checker) declare(name string, p ast.Pos) {
	scope := c.scopes[len(c.scopes)-1]
	if _, exists := scope[name]; exists {
		c.errorf(p, "duplicate declaration of %q", name)
		return
	}
	scope[name] = &Symbol{Name: name, Pos: p, Slot: c.nextSlot}
	c.nextSlot++
}

func (c *Checker) resolve(id *ast.Ident) {
	sym := c.lookup(id.Name)
	if sym == nil {
		c.errorf(id.Pos, "undeclared variable %q", id.Name)
		return
	}
	c.Resolved[id] = sym
}

func (c *Checker) checkExpr(e ast.Expr) {
	switch e := e.(type) {
	case nil:
		return
	case *ast.Ident:
		c.resolve(e)
	case *ast.Unary:
		c.checkExpr(e.X)
	case *ast.Binary:
		c.checkExpr(e.X)
		c.checkExpr(e.Y)
	}
}

func (c *Checker) checkStmt(s ast.Stmt) {
	switch s := s.(type) {
	case *ast.VarDecl:
		// The initializer cannot see the name being declared.
		c.checkExpr(s.Value)
		c.declare(s.Name, s.Pos)
	case *ast.Assign:
		c.checkExpr(s.Value)
		c.resolve(s.Target)
	case *ast.Block:
		c.pushScope()
		for _, inner := range s.Stmts {
			c.checkStmt(inner)
		}
		c.popScope()
	case *ast.If:
		c.checkExpr(s.Cond)
		c.checkStmt(s.Then)
		if s.Else != nil {
			c.checkStmt(s.Else)
		}
	case *ast.While:
		c.checkExpr(s.Cond)
		c.checkStmt(s.Body)
	}
}
