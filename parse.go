package gosym

import (
	"context"
	"math/big"
	"strconv"
	"strings"
)

const (
	MaxInputBytes         = 16384
	MaxParseDepth         = 128
	MaxParseTokens        = 4096
	MaxScientificExponent = 1024
	MaxNumberDigits       = 1024
)

// TokenKind identifies lexical tokens produced by Tokenize.
type TokenKind uint8

const (
	TokenEOF TokenKind = iota
	TokenNumber
	TokenIdent
	TokenPlus
	TokenMinus
	TokenStar
	TokenSlash
	TokenCaret
	TokenLParen
	TokenRParen
	TokenComma
)

func (k TokenKind) String() string {
	switch k {
	case TokenEOF:
		return "eof"
	case TokenNumber:
		return "number"
	case TokenIdent:
		return "ident"
	case TokenPlus:
		return "+"
	case TokenMinus:
		return "-"
	case TokenStar:
		return "*"
	case TokenSlash:
		return "/"
	case TokenCaret:
		return "^"
	case TokenLParen:
		return "("
	case TokenRParen:
		return ")"
	case TokenComma:
		return ","
	default:
		return "unknown"
	}
}

// Token is a lexical unit with its source text and half-open byte Span.
type Token struct {
	Kind TokenKind
	Text string
	Span Span
}

// ParseOptions configures lexical and syntactic parsing limits and modes.
// Zero values use safe built-in defaults and explicit multiplication mode.
type ParseOptions struct {
	ImplicitMul     bool // allow implicit multiplication (default false: explicit mode)
	MaxBytes        int  // maximum input byte length (0 uses MaxInputBytes)
	MaxTokens       int  // maximum token count excluding EOF (0 uses MaxParseTokens)
	MaxDepth        int  // maximum nesting depth (0 uses MaxParseDepth)
	MaxExponent     int  // maximum |exponent| in scientific notation (0 uses MaxScientificExponent)
	MaxNumberDigits int  // maximum significand digits in a number literal (0 uses MaxNumberDigits)
}

func (o ParseOptions) normalized() (ParseOptions, error) {
	if o.MaxBytes < 0 || o.MaxTokens < 0 || o.MaxDepth < 0 || o.MaxExponent < 0 || o.MaxNumberDigits < 0 {
		return ParseOptions{}, newError(ErrorMalformed, "parse", "parse limits must not be negative")
	}
	if o.MaxBytes == 0 {
		o.MaxBytes = MaxInputBytes
	}
	if o.MaxTokens == 0 {
		o.MaxTokens = MaxParseTokens
	}
	if o.MaxDepth == 0 {
		o.MaxDepth = MaxParseDepth
	}
	if o.MaxExponent == 0 {
		o.MaxExponent = MaxScientificExponent
	}
	if o.MaxNumberDigits == 0 {
		o.MaxNumberDigits = MaxNumberDigits
	}
	return o, nil
}

// Tokenize lexes s using default safe limits and returns all tokens ending with
// a TokenEOF sentinel.
func Tokenize(s string) ([]Token, error) {
	return TokenizeWithOptions(s, ParseOptions{})
}

// TokenizeWithOptions lexes s according to opts and returns all tokens ending
// with a TokenEOF sentinel.
func TokenizeWithOptions(s string, opts ParseOptions) ([]Token, error) {
	opts, err := opts.normalized()
	if err != nil {
		return nil, err
	}
	return tokenize(context.Background(), s, opts, nil)
}

func tokenize(ctx context.Context, s string, opts ParseOptions, bs *budgetState) ([]Token, error) {
	if len(s) > opts.MaxBytes {
		return nil, errorf(ErrorBudgetExceeded, "parse", "input exceeds %d bytes", opts.MaxBytes)
	}
	tokens := make([]Token, 0, min(len(s)/2+2, 64))
	i := 0
	for i < len(s) {
		if bs != nil {
			if err := bs.checkContext(); err != nil {
				return nil, err
			}
		} else if err := ctx.Err(); err != nil {
			return nil, &Error{Kind: ErrorCanceled, Op: "parse", Message: "operation canceled", Cause: err}
		}
		b := s[i]
		if b == ' ' || b == '\t' || b == '\r' || b == '\n' {
			i++
			continue
		}
		if len(tokens) >= opts.MaxTokens {
			return nil, parseSpanError(ErrorBudgetExceeded, Span{Start: i, End: i}, "token limit exceeded")
		}
		start := i
		switch {
		case b == '+':
			i++
			tokens = append(tokens, Token{Kind: TokenPlus, Text: "+", Span: Span{Start: start, End: i}})
		case b == '-':
			i++
			tokens = append(tokens, Token{Kind: TokenMinus, Text: "-", Span: Span{Start: start, End: i}})
		case b == '*':
			if i+1 < len(s) && s[i+1] == '*' {
				i += 2
				tokens = append(tokens, Token{Kind: TokenCaret, Text: "**", Span: Span{Start: start, End: i}})
			} else {
				i++
				tokens = append(tokens, Token{Kind: TokenStar, Text: "*", Span: Span{Start: start, End: i}})
			}
		case b == '/':
			i++
			tokens = append(tokens, Token{Kind: TokenSlash, Text: "/", Span: Span{Start: start, End: i}})
		case b == '^':
			i++
			tokens = append(tokens, Token{Kind: TokenCaret, Text: "^", Span: Span{Start: start, End: i}})
		case b == '(':
			i++
			tokens = append(tokens, Token{Kind: TokenLParen, Text: "(", Span: Span{Start: start, End: i}})
		case b == ')':
			i++
			tokens = append(tokens, Token{Kind: TokenRParen, Text: ")", Span: Span{Start: start, End: i}})
		case b == ',':
			i++
			tokens = append(tokens, Token{Kind: TokenComma, Text: ",", Span: Span{Start: start, End: i}})
		case digit(b) || b == '.':
			dots := 0
			digits := 0
			for i < len(s) && (digit(s[i]) || s[i] == '.') {
				if s[i] == '.' {
					dots++
				} else {
					digits++
				}
				i++
			}
			if dots > 1 || digits == 0 {
				return nil, parseSpanError(ErrorMalformed, Span{Start: start, End: i}, "invalid number")
			}
			if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
				expStart := i
				j := i + 1
				if j < len(s) && (s[j] == '+' || s[j] == '-') {
					j++
				}
				if j < len(s) && digit(s[j]) {
					for j < len(s) && digit(s[j]) {
						j++
					}
					i = j
				} else if !opts.ImplicitMul {
					// In explicit mode, a trailing 'e'/'E' attached to a number
					// without valid exponent digits is a malformed scientific literal.
					i = j
					return nil, parseSpanError(ErrorMalformed, Span{Start: expStart, End: i}, "invalid scientific exponent")
				}
			}
			tokens = append(tokens, Token{Kind: TokenNumber, Text: s[start:i], Span: Span{Start: start, End: i}})
		case letter(b):
			for i < len(s) && (letter(s[i]) || digit(s[i])) {
				i++
			}
			tokens = append(tokens, Token{Kind: TokenIdent, Text: s[start:i], Span: Span{Start: start, End: i}})
		default:
			return nil, parseSpanError(ErrorMalformed, Span{Start: start, End: start + 1}, "unexpected character")
		}
	}
	tokens = append(tokens, Token{Kind: TokenEOF, Span: Span{Start: len(s), End: len(s)}})
	return tokens, nil
}

func parseSpanError(kind ErrorKind, span Span, msg string) error {
	return &Error{
		Kind:      kind,
		Op:        "parse",
		Message:   msg,
		Offset:    span.Start,
		HasOffset: true,
		Span:      span,
	}
}

type parser struct {
	c      *Context
	tokens []Token
	pos    int
	depth  int
	opts   ParseOptions
	bs     *budgetState
}

// Parse parses s using explicit multiplication mode and default safe limits.
func (c *Context) Parse(s string) (Expr, error) {
	return c.ParseWithOptions(s, ParseOptions{})
}

// ParseWithOptions parses s according to opts.
func (c *Context) ParseWithOptions(s string, opts ParseOptions) (Expr, error) {
	return c.ParseContext(context.Background(), s, opts, Budget{})
}

// ParseContext parses s according to opts while honoring ctx cancellation and
// per-operation resource budgets.
func (c *Context) ParseContext(ctx context.Context, s string, opts ParseOptions, budget Budget) (Expr, error) {
	opts, err := opts.normalized()
	if err != nil {
		return Expr{}, err
	}
	bs, err := newBudgetState(ctx, c, "parse", budget)
	if err != nil {
		return Expr{}, err
	}
	tokens, err := tokenize(ctx, s, opts, bs)
	if err != nil {
		return Expr{}, err
	}
	p := parser{
		c:      c,
		tokens: tokens,
		opts:   opts,
		bs:     bs,
	}
	e, _, err := p.expr(0)
	if err != nil {
		return Expr{}, err
	}
	if tok := p.peek(); tok.Kind != TokenEOF {
		return Expr{}, parseSpanError(ErrorMalformed, tok.Span, "unexpected token")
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

func (p *parser) peek() Token {
	if p.pos >= len(p.tokens) {
		return p.tokens[len(p.tokens)-1]
	}
	return p.tokens[p.pos]
}

func (p *parser) next() Token {
	tok := p.peek()
	if p.pos < len(p.tokens)-1 {
		p.pos++
	}
	return tok
}

func digit(b byte) bool  { return b >= '0' && b <= '9' }
func letter(b byte) bool { return b == '_' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' }

func canImplicitMul(prev, next TokenKind) bool {
	switch prev {
	case TokenNumber:
		return next == TokenIdent || next == TokenLParen
	case TokenRParen:
		return next == TokenNumber || next == TokenIdent || next == TokenLParen
	case TokenIdent:
		return next == TokenIdent || next == TokenLParen
	default:
		return false
	}
}

func (p *parser) expr(minBP int) (Expr, TokenKind, error) {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > p.opts.MaxDepth {
		return Expr{}, TokenEOF, parseSpanError(ErrorBudgetExceeded, p.peek().Span, "nesting limit")
	}
	if err := p.bs.checkDepth(p.depth); err != nil {
		return Expr{}, TokenEOF, err
	}
	if err := p.bs.consumeWork(1); err != nil {
		return Expr{}, TokenEOF, err
	}

	var lhs Expr
	var lastKind TokenKind
	tok := p.peek()
	switch tok.Kind {
	case TokenPlus, TokenMinus:
		p.next()
		rhs, rk, err := p.expr(30)
		if err != nil {
			return Expr{}, TokenEOF, err
		}
		lhs = rhs
		if tok.Kind == TokenMinus {
			lhs = p.c.Neg(lhs)
		}
		lastKind = rk
	case TokenLParen:
		p.next()
		inner, _, err := p.expr(0)
		if err != nil {
			return Expr{}, TokenEOF, err
		}
		closeTok := p.peek()
		if closeTok.Kind != TokenRParen {
			return Expr{}, TokenEOF, parseSpanError(ErrorMalformed, closeTok.Span, "expected )")
		}
		p.next()
		lhs = inner
		lastKind = TokenRParen
	case TokenNumber:
		p.next()
		r, err := parseNumberLiteral(tok.Text, tok.Span, p.opts.MaxNumberDigits, p.opts.MaxExponent)
		if err != nil {
			return Expr{}, TokenEOF, err
		}
		if err := p.bs.checkRatBits(r); err != nil {
			return Expr{}, TokenEOF, err
		}
		lhs = p.c.Rat(r)
		lastKind = TokenNumber
	case TokenIdent:
		p.next()
		name := tok.Text
		if name == "undefined" || name == "nan" {
			lhs = p.c.Undefined()
			lastKind = TokenIdent
		} else if p.peek().Kind == TokenLParen {
			p.next()
			var args []Expr
			if p.peek().Kind != TokenRParen {
				for {
					a, _, err := p.expr(0)
					if err != nil {
						return Expr{}, TokenEOF, err
					}
					args = append(args, a)
					if p.peek().Kind != TokenComma {
						break
					}
					p.next()
				}
			}
			closeTok := p.peek()
			if closeTok.Kind != TokenRParen {
				return Expr{}, TokenEOF, parseSpanError(ErrorMalformed, closeTok.Span, "expected )")
			}
			p.next()
			if name == "lambda" && len(args) == 2 && args[0].Kind() == Symbol {
				lhs = p.c.Lambda(args[0], args[1])
			} else if name == "ncmul" && len(args) >= 1 {
				lhs = p.c.NonCommMul(args...)
			} else {
				lhs = p.c.Call(name, args...)
			}
			lastKind = TokenRParen
		} else {
			switch name {
			case ConstPi:
				lhs = p.c.Pi()
			case ConstE:
				lhs = p.c.E()
			case ConstI:
				lhs = p.c.I()
			case ConstInfinity:
				lhs = p.c.Infinity()
			case ConstComplexInfinity:
				lhs = p.c.ComplexInfinity()
			default:
				lhs = p.c.Symbol(name)
			}
			lastKind = TokenIdent
		}
	default:
		return Expr{}, TokenEOF, parseSpanError(ErrorMalformed, tok.Span, "expected expression")
	}

	if err := p.bs.checkNodes(); err != nil {
		return Expr{}, TokenEOF, err
	}

	for {
		nextTok := p.peek()
		op := nextTok.Kind
		implicit := false
		l, r := 0, 0
		switch op {
		case TokenPlus, TokenMinus:
			l, r = 10, 11
		case TokenStar, TokenSlash:
			l, r = 20, 21
		case TokenCaret:
			l, r = 40, 40
		default:
			if p.opts.ImplicitMul && canImplicitMul(lastKind, op) {
				op = TokenStar
				implicit = true
				l, r = 20, 21
			} else {
				return lhs, lastKind, nil
			}
		}
		if l < minBP {
			return lhs, lastKind, nil
		}
		if !implicit {
			p.next()
		}
		if err := p.bs.consumeWork(1); err != nil {
			return Expr{}, TokenEOF, err
		}
		rhs, rk, err := p.expr(r)
		if err != nil {
			return Expr{}, TokenEOF, err
		}
		switch op {
		case TokenPlus:
			lhs = p.c.Add(lhs, rhs)
		case TokenMinus:
			lhs = p.c.Sub(lhs, rhs)
		case TokenStar:
			lhs = p.c.Mul(lhs, rhs)
		case TokenSlash:
			lhs = p.c.Div(lhs, rhs)
		case TokenCaret:
			lhs = p.c.Pow(lhs, rhs)
		}
		lastKind = rk
		if err := p.bs.checkExprBits(lhs); err != nil {
			return Expr{}, TokenEOF, err
		}
		if err := p.bs.checkNodes(); err != nil {
			return Expr{}, TokenEOF, err
		}
	}
}

func parseNumberLiteral(s string, span Span, maxDigits, maxExp int) (*big.Rat, error) {
	mantissa := s
	exp := 0
	if idx := strings.IndexAny(s, "eE"); idx >= 0 {
		mantissa = s[:idx]
		expStr := s[idx+1:]
		v, err := strconv.Atoi(expStr)
		if err != nil {
			// Check whether it's an integer overflow vs malformed syntax.
			if ne, ok := err.(*strconv.NumError); ok && ne.Err == strconv.ErrRange {
				return nil, parseSpanError(ErrorBudgetExceeded, span, "scientific exponent exceeds limit")
			}
			return nil, parseSpanError(ErrorMalformed, span, "invalid scientific exponent")
		}
		if v > maxExp || v < -maxExp {
			return nil, parseSpanError(ErrorBudgetExceeded, span, "scientific exponent exceeds limit")
		}
		exp = v
	}
	if strings.Count(mantissa, ".") > 1 {
		return nil, parseSpanError(ErrorMalformed, span, "invalid number")
	}
	whole, frac, _ := strings.Cut(mantissa, ".")
	digits := whole + frac
	if len(digits) == 0 {
		return nil, parseSpanError(ErrorMalformed, span, "invalid number")
	}
	if len(digits) > maxDigits {
		return nil, parseSpanError(ErrorBudgetExceeded, span, "number literal exceeds digit limit")
	}
	n, ok := new(big.Int).SetString(digits, 10)
	if !ok {
		return nil, parseSpanError(ErrorMalformed, span, "invalid number")
	}
	shift := exp - len(frac)
	if shift >= 0 {
		scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(shift)), nil)
		return new(big.Rat).SetInt(new(big.Int).Mul(n, scale)), nil
	}
	den := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(-shift)), nil)
	return new(big.Rat).SetFrac(n, den), nil
}
