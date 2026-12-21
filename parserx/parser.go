package parserx

import (
	"compiler/ast"
	"compiler/tokenx"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type Parser struct {
	tokens       []tokenx.Token
	currentIndex int
	currentToken tokenx.Token
	errors       []tokenx.Diagnostic
}

func New(tokens []tokenx.Token) *Parser {
	p := &Parser{tokens: tokens}
	if len(tokens) > 0 {
		p.currentToken = tokens[0]
	}
	return p
}

func (p *Parser) nextToken() {
	p.currentIndex++
	if p.currentIndex < len(p.tokens) {
		p.currentToken = p.tokens[p.currentIndex]
	} else {
		p.currentToken = tokenx.Token{Type: tokenx.EOF}
	}
}

func (p *Parser) errorf(tok tokenx.Token, format string, args ...any) {
	p.errors = append(p.errors, tokenx.Diagnostic{
		Line: tok.Line,
		Col:  tok.Col,
		Msg:  fmt.Sprintf(format, args...),
	})
}

func pos(tok tokenx.Token) ast.Pos {
	return ast.Pos{Line: tok.Line, Col: tok.Col}
}

// expect consumes the current token when it has the wanted type. On a
// mismatch it records a diagnostic and leaves the token in place so the
// caller's recovery can decide what to do with it.
func (p *Parser) expect(t tokenx.TokenType, what string) tokenx.Token {
	tok := p.currentToken
	if tok.Type == t {
		p.nextToken()
		return tok
	}
	p.errorf(tok, "expected %s, got %s (%q)", what, tok.Type, tok.Lit)
	return tok
}

func (p *Parser) parseProgram() []ast.Stmt {
	var stmts []ast.Stmt
	for p.currentToken.Type != tokenx.EOF {
		if s := p.parseStatement(); s != nil {
			stmts = append(stmts, s)
		}
	}
	return stmts
}

func (p *Parser) parseStatement() ast.Stmt {
	before := len(p.errors)
	var stmt ast.Stmt

	switch p.currentToken.Type {
	case tokenx.KEYWORD_VAR:
		stmt = p.parseVarDecl()
	case tokenx.KEYWORD_IF:
		stmt = p.parseIf()
	case tokenx.KEYWORD_WHILE:
		stmt = p.parseWhile()
	case tokenx.KEYWORD_PRINT:
		stmt = p.parsePrint()
	case tokenx.ID:
		stmt = p.parseAssignment()
	case tokenx.LBRACE:
		stmt = p.parseBlock()
	case tokenx.SEMICOLON:
		p.nextToken()
	default:
		p.errorf(p.currentToken, "unexpected %s (%q)", p.currentToken.Type, p.currentToken.Lit)
		p.nextToken()
	}

	if len(p.errors) > before {
		p.synchronize()
	}
	return stmt
}

// synchronize skips the rest of a broken statement. It consumes a
// semicolon, stops before a token that can start a new statement and
// leaves } and EOF for the enclosing block or program.
func (p *Parser) synchronize() {
	for p.currentToken.Type != tokenx.EOF {
		switch p.currentToken.Type {
		case tokenx.SEMICOLON:
			p.nextToken()
			return
		case tokenx.KEYWORD_VAR, tokenx.KEYWORD_IF, tokenx.KEYWORD_WHILE,
			tokenx.KEYWORD_FUNC, tokenx.KEYWORD_RETURN, tokenx.KEYWORD_PRINT,
			tokenx.RBRACE:
			return
		}
		p.nextToken()
	}
}

func (p *Parser) parseVarDecl() ast.Stmt {
	start := p.currentToken
	p.nextToken() // var

	name := ""
	if p.currentToken.Type == tokenx.ID {
		name = p.currentToken.Lit
		p.nextToken()
	} else {
		p.errorf(p.currentToken, "expected identifier after var, got %s", p.currentToken.Type)
	}

	p.expect(tokenx.ASSIGN, "=")
	value := p.parseExpr()
	if value == nil {
		p.synchronize()
	} else {
		p.expect(tokenx.SEMICOLON, ";")
	}

	return &ast.VarDecl{Pos: pos(start), Name: name, Value: value}
}

func (p *Parser) parseAssignment() ast.Stmt {
	start := p.currentToken
	target := &ast.Ident{Pos: pos(start), Name: start.Lit}
	p.nextToken()

	p.expect(tokenx.ASSIGN, "=")
	value := p.parseExpr()
	if value == nil {
		p.synchronize()
	} else {
		p.expect(tokenx.SEMICOLON, ";")
	}

	return &ast.Assign{Pos: pos(start), Target: target, Value: value}
}

func (p *Parser) parseIf() ast.Stmt {
	start := p.currentToken
	p.nextToken()

	p.expect(tokenx.LPAREN, "(")
	cond := p.parseExpr()
	p.expect(tokenx.RPAREN, ")")
	then := p.parseBlock()

	var els *ast.Block
	if p.currentToken.Type == tokenx.KEYWORD_ELSE {
		p.nextToken()
		if p.currentToken.Type == tokenx.LBRACE {
			els = p.parseBlock()
		} else {
			p.errorf(p.currentToken, "expected { after else, got %s", p.currentToken.Type)
		}
	}

	return &ast.If{Pos: pos(start), Cond: cond, Then: then, Else: els}
}

func (p *Parser) parseWhile() ast.Stmt {
	start := p.currentToken
	p.nextToken()

	p.expect(tokenx.LPAREN, "(")
	cond := p.parseExpr()
	p.expect(tokenx.RPAREN, ")")
	body := p.parseBlock()

	return &ast.While{Pos: pos(start), Cond: cond, Body: body}
}

func (p *Parser) parsePrint() ast.Stmt {
	start := p.currentToken
	p.nextToken()

	p.expect(tokenx.LPAREN, "(")
	value := p.parseExpr()
	p.expect(tokenx.RPAREN, ")")
	p.expect(tokenx.SEMICOLON, ";")

	return &ast.Print{Pos: pos(start), Value: value}
}

func (p *Parser) parseBlock() *ast.Block {
	block := &ast.Block{Pos: pos(p.currentToken)}
	if p.currentToken.Type != tokenx.LBRACE {
		p.errorf(p.currentToken, "expected {, got %s", p.currentToken.Type)
		return block
	}
	p.nextToken()

	for p.currentToken.Type != tokenx.RBRACE && p.currentToken.Type != tokenx.EOF {
		if s := p.parseStatement(); s != nil {
			block.Stmts = append(block.Stmts, s)
		}
	}

	if p.currentToken.Type == tokenx.RBRACE {
		p.nextToken()
	} else {
		p.errorf(p.currentToken, "expected }, got %s", p.currentToken.Type)
	}
	return block
}

func (p *Parser) parseBinary(operands func() ast.Expr, ops ...tokenx.TokenType) ast.Expr {
	x := operands()
	for slices.Contains(ops, p.currentToken.Type) {
		op := p.currentToken
		p.nextToken()
		x = &ast.Binary{Pos: pos(op), Op: op.Type, X: x, Y: operands()}
	}
	return x
}

func (p *Parser) parseExpr() ast.Expr {
	return p.parseBinary(p.parseAnd, tokenx.OR)
}

func (p *Parser) parseAnd() ast.Expr {
	return p.parseBinary(p.parseEquality, tokenx.AND)
}

func (p *Parser) parseEquality() ast.Expr {
	return p.parseBinary(p.parseRelation, tokenx.EQ, tokenx.NOT_EQ)
}

func (p *Parser) parseRelation() ast.Expr {
	return p.parseBinary(p.parseSum, tokenx.LT, tokenx.GT, tokenx.LTE, tokenx.GTE)
}

func (p *Parser) parseSum() ast.Expr {
	return p.parseBinary(p.parseProduct, tokenx.PLUS, tokenx.MINUS)
}

func (p *Parser) parseProduct() ast.Expr {
	return p.parseBinary(p.parseUnary, tokenx.ASTERISK, tokenx.SLASH)
}

func (p *Parser) parseUnary() ast.Expr {
	if p.currentToken.Type == tokenx.MINUS || p.currentToken.Type == tokenx.BANG {
		op := p.currentToken
		p.nextToken()
		return &ast.Unary{Pos: pos(op), Op: op.Type, X: p.parseUnary()}
	}
	return p.parseFactor()
}

func (p *Parser) parseFactor() ast.Expr {
	tok := p.currentToken
	switch tok.Type {
	case tokenx.INTEGER:
		p.nextToken()
		value, err := strconv.ParseInt(tok.Lit, 10, 64)
		if err != nil {
			p.errorf(tok, "invalid integer %q", tok.Lit)
			return nil
		}
		return &ast.IntLit{Pos: pos(tok), Value: value}
	case tokenx.REAL:
		p.nextToken()
		value, err := strconv.ParseFloat(tok.Lit, 64)
		if err != nil {
			p.errorf(tok, "invalid real %q", tok.Lit)
			return nil
		}
		return &ast.RealLit{Pos: pos(tok), Value: value}
	case tokenx.STRING:
		p.nextToken()
		return &ast.StringLit{Pos: pos(tok), Value: decodeString(tok.Lit)}
	case tokenx.KEYWORD_TRUE:
		p.nextToken()
		return &ast.BoolLit{Pos: pos(tok), Value: true}
	case tokenx.KEYWORD_FALSE:
		p.nextToken()
		return &ast.BoolLit{Pos: pos(tok), Value: false}
	case tokenx.ID:
		p.nextToken()
		return &ast.Ident{Pos: pos(tok), Name: tok.Lit}
	case tokenx.LPAREN:
		p.nextToken()
		expr := p.parseExpr()
		p.expect(tokenx.RPAREN, ")")
		return expr
	default:
		p.errorf(tok, "expected expression, got %s (%q)", tok.Type, tok.Lit)
		return nil
	}
}

// decodeString turns the raw lexeme (quotes included) into its value.
// The lexer has already validated the escapes.
func decodeString(raw string) string {
	body := raw[1 : len(raw)-1]
	var b strings.Builder
	for i := 0; i < len(body); i++ {
		if body[i] != '\\' {
			b.WriteByte(body[i])
			continue
		}
		i++
		if i >= len(body) {
			break
		}
		switch body[i] {
		case '"':
			b.WriteByte('"')
		case '\\':
			b.WriteByte('\\')
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		}
	}
	return b.String()
}

// Parse returns the parsed statements and any diagnostics. It never prints.
func (p *Parser) Parse() ([]ast.Stmt, []tokenx.Diagnostic) {
	stmts := p.parseProgram()
	return stmts, p.errors
}
