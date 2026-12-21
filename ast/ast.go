package ast

import "compiler/tokenx"

// Pos is a 1-based source position.
type Pos struct{ Line, Col int }

// Expr is any expression node. Stmt is any statement node.
type Expr interface{ Position() Pos }
type Stmt interface{ Position() Pos }

// Expressions

type IntLit struct {
	Pos   Pos
	Value int64
}

type RealLit struct {
	Pos   Pos
	Value float64
}

type StringLit struct {
	Pos   Pos
	Value string
}

type BoolLit struct {
	Pos   Pos
	Value bool
}

type Ident struct {
	Pos  Pos
	Name string
}

type Unary struct {
	Pos Pos // operator position
	Op  tokenx.TokenType
	X   Expr
}

type Binary struct {
	Pos Pos // operator position
	Op  tokenx.TokenType
	X   Expr
	Y   Expr
}

// Statements

type VarDecl struct {
	Pos   Pos
	Name  string
	Value Expr
}

type Assign struct {
	Pos    Pos
	Target *Ident
	Value  Expr
}

type Block struct {
	Pos   Pos
	Stmts []Stmt
}

type If struct {
	Pos  Pos
	Cond Expr
	Then *Block
	Else *Block
}

type While struct {
	Pos  Pos
	Cond Expr
	Body *Block
}

func (e *IntLit) Position() Pos    { return e.Pos }
func (e *RealLit) Position() Pos   { return e.Pos }
func (e *StringLit) Position() Pos { return e.Pos }
func (e *BoolLit) Position() Pos   { return e.Pos }
func (e *Ident) Position() Pos     { return e.Pos }
func (e *Unary) Position() Pos     { return e.Pos }
func (e *Binary) Position() Pos    { return e.Pos }

func (s *VarDecl) Position() Pos { return s.Pos }
func (s *Assign) Position() Pos  { return s.Pos }
func (s *Block) Position() Pos   { return s.Pos }
func (s *If) Position() Pos      { return s.Pos }
func (s *While) Position() Pos   { return s.Pos }
