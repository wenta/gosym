package gosym

import (
	"math/big"
	"strings"
)

const MaxInputBytes = 16384
const MaxParseDepth = 128

type parser struct {
	c        *Context
	s        string
	i, depth int
}

func (c *Context) Parse(s string) (Expr, error) {
	if len(s) > MaxInputBytes {
		return Expr{}, errorf(ErrorMalformed, "parse", "input exceeds %d bytes", MaxInputBytes)
	}
	p := parser{c: c, s: s}
	e, err := p.expr(0)
	if err != nil {
		return Expr{}, err
	}
	p.space()
	if p.i != len(s) {
		return Expr{}, p.err("unexpected token")
	}
	return e, nil
}
func (c *Context) MustParse(s string) Expr {
	e, err := c.Parse(s)
	if err != nil {
		panic(err)
	}
	return e
}
func (p *parser) err(s string) error {
	return &Error{Kind: ErrorMalformed, Op: "parse", Message: s, Offset: p.i, HasOffset: true}
}
func (p *parser) space() {
	for p.i < len(p.s) && strings.ContainsRune(" \t\r\n", rune(p.s[p.i])) {
		p.i++
	}
}
func (p *parser) peek() byte {
	p.space()
	if p.i == len(p.s) {
		return 0
	}
	return p.s[p.i]
}
func digit(b byte) bool  { return b >= '0' && b <= '9' }
func letter(b byte) bool { return b == '_' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' }
func (p *parser) expr(min int) (Expr, error) {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > MaxParseDepth {
		return Expr{}, p.err("nesting limit")
	}
	var lhs Expr
	var err error
	b := p.peek()
	switch {
	case b == '+' || b == '-':
		p.i++
		lhs, err = p.expr(30)
		if err == nil && b == '-' {
			lhs = p.c.Neg(lhs)
		}
	case b == '(':
		p.i++
		lhs, err = p.expr(0)
		if err == nil {
			if p.peek() != ')' {
				return Expr{}, p.err("expected )")
			}
			p.i++
		}
	case digit(b) || b == '.':
		start := p.i
		for p.i < len(p.s) && (digit(p.s[p.i]) || p.s[p.i] == '.') {
			p.i++
		}
		r, ok := decimal(p.s[start:p.i])
		if !ok {
			return Expr{}, p.err("invalid number")
		}
		lhs = p.c.Rat(r)
	case letter(b):
		start := p.i
		for p.i < len(p.s) && (letter(p.s[p.i]) || digit(p.s[p.i])) {
			p.i++
		}
		name := p.s[start:p.i]
		if name == "undefined" {
			lhs = p.c.Undefined()
		} else if p.peek() == '(' {
			p.i++
			var args []Expr
			if p.peek() != ')' {
				for {
					a, e := p.expr(0)
					if e != nil {
						return Expr{}, e
					}
					args = append(args, a)
					if p.peek() != ',' {
						break
					}
					p.i++
				}
			}
			if p.peek() != ')' {
				return Expr{}, p.err("expected )")
			}
			p.i++
			lhs = p.c.Call(name, args...)
		} else {
			lhs = p.c.Symbol(name)
		}
	default:
		return Expr{}, p.err("expected expression")
	}
	if err != nil {
		return Expr{}, err
	}
	for {
		op := p.peek()
		l, r, size := 0, 0, 1
		switch op {
		case '+', '-':
			l, r = 10, 11
		case '*', '/':
			l, r = 20, 21
			if op == '*' && p.i+1 < len(p.s) && p.s[p.i+1] == '*' {
				op = '^'
				l, r, size = 40, 40, 2
			}
		case '^':
			l, r = 40, 40
		default:
			return lhs, nil
		}
		if l < min {
			return lhs, nil
		}
		p.i += size
		rhs, e := p.expr(r)
		if e != nil {
			return Expr{}, e
		}
		switch op {
		case '+':
			lhs = p.c.Add(lhs, rhs)
		case '-':
			lhs = p.c.Sub(lhs, rhs)
		case '*':
			lhs = p.c.Mul(lhs, rhs)
		case '/':
			lhs = p.c.Div(lhs, rhs)
		case '^':
			lhs = p.c.Pow(lhs, rhs)
		}
	}
}

func decimal(s string) (*big.Rat, bool) {
	if strings.Count(s, ".") > 1 {
		return nil, false
	}
	whole, frac, _ := strings.Cut(s, ".")
	digits := whole + frac
	n, ok := new(big.Int).SetString(digits, 10)
	if !ok {
		return nil, false
	}
	den := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(len(frac))), nil)
	return new(big.Rat).SetFrac(n, den), true
}
