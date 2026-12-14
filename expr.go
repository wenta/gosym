// Package gosym implements exact symbolic mathematics in pure Go.
package gosym

import (
	"math/big"
	"sort"
	"strconv"
	"strings"
	"sync"
)

const Version = "0.0.1"
const MaxExactPower = 1024
const MaxExactPowerBits = 65536

type Kind uint8

const (
	Invalid Kind = iota
	Number
	Symbol
	Sum
	Product
	Power
	Function
	Undefined
)

type node struct {
	id    uint64
	hash  uint64
	kind  Kind
	name  string
	rat   *big.Rat
	args  []Expr
	owner *Context
	text  string
	once  sync.Once
}

// Expr is an immutable handle. Its zero value is invalid. Equal handles in one
// Context share storage; handles from different contexts must not be mixed.
type Expr struct{ n *node }

func (e Expr) Kind() Kind {
	if e.n == nil {
		return Invalid
	}
	return e.n.kind
}
func (e Expr) ID() uint64 {
	if e.n == nil {
		return 0
	}
	return e.n.id
}
func (e Expr) String() string {
	if e.n == nil {
		return "<invalid>"
	}
	e.n.once.Do(func() { e.n.text = format(e) })
	return e.n.text
}
func (e Expr) Name() string {
	if e.n == nil {
		return ""
	}
	return e.n.name
}
func (e Expr) Args() []Expr {
	if e.n == nil {
		return nil
	}
	return append([]Expr(nil), e.n.args...)
}
func (e Expr) Rational() (*big.Rat, bool) {
	if e.Kind() != Number {
		return nil, false
	}
	return new(big.Rat).Set(e.n.rat), true
}
func (e Expr) Equal(other Expr) bool { return e.n != nil && e.n == other.n }

// Context owns an interned expression DAG. Safe for concurrent use. Create a
// fresh Context for a bounded workload; nodes live until its Context is freed.
type Context struct {
	mu    sync.Mutex
	nodes map[uint64][]*node
	next  uint64
	count int
}

func New() *Context               { return &Context{nodes: make(map[uint64][]*node)} }
func (c *Context) NodeCount() int { c.mu.Lock(); defer c.mu.Unlock(); return c.count }
func (c *Context) check(es ...Expr) {
	for _, e := range es {
		if e.n == nil || e.n.owner != c {
			panic(newError(ErrorContextMismatch, "expression", "invalid expression or foreign context"))
		}
	}
}
func (c *Context) intern(k Kind, name string, r *big.Rat, args []Expr) Expr {
	hash := structuralHash(k, name, r, args)
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, n := range c.nodes[hash] {
		if sameNode(n, k, name, r, args) {
			return Expr{n}
		}
	}
	if c.nodes == nil {
		c.nodes = make(map[uint64][]*node)
	}
	c.next++
	n := &node{id: c.next, hash: hash, kind: k, name: name, rat: r, args: append([]Expr(nil), args...), owner: c}
	c.nodes[hash] = append(c.nodes[hash], n)
	c.count++
	return Expr{n}
}

const hashOffset64 = 14695981039346656037
const hashPrime64 = 1099511628211

func hashByte(h uint64, b byte) uint64 { return (h ^ uint64(b)) * hashPrime64 }
func hashUint64(h, v uint64) uint64 {
	for i := 0; i < 8; i++ {
		h = hashByte(h, byte(v))
		v >>= 8
	}
	return h
}
func hashBytes(h uint64, bs []byte) uint64 {
	h = hashUint64(h, uint64(len(bs)))
	for _, b := range bs {
		h = hashByte(h, b)
	}
	return h
}
func hashBigInt(h uint64, n *big.Int) uint64 {
	h = hashByte(h, byte(n.Sign()+1))
	return hashBytes(h, n.Bytes())
}
func structuralHash(k Kind, name string, r *big.Rat, args []Expr) uint64 {
	h := hashByte(hashOffset64, byte(k))
	h = hashBytes(h, []byte(name))
	if r == nil {
		h = hashByte(h, 0)
	} else {
		h = hashByte(h, 1)
		h = hashBigInt(h, r.Num())
		h = hashBigInt(h, r.Denom())
	}
	h = hashUint64(h, uint64(len(args)))
	for _, a := range args {
		h = hashUint64(h, a.n.hash)
	}
	return h
}
func sameNode(n *node, k Kind, name string, r *big.Rat, args []Expr) bool {
	if n.kind != k || n.name != name || (n.rat == nil) != (r == nil) || len(n.args) != len(args) {
		return false
	}
	if r != nil && n.rat.Cmp(r) != 0 {
		return false
	}
	for i, a := range args {
		if n.args[i].n != a.n {
			return false
		}
	}
	return true
}
func (c *Context) Int(v int64) Expr { return c.Rat(new(big.Rat).SetInt64(v)) }
func (c *Context) Rat(r *big.Rat) Expr {
	if r == nil {
		panic(newError(ErrorMalformed, "rational", "nil value"))
	}
	return c.intern(Number, "", new(big.Rat).Set(r), nil)
}
func (c *Context) Symbol(name string) Expr {
	if !validName(name) {
		panic(newError(ErrorMalformed, "symbol", "invalid name"))
	}
	return c.intern(Symbol, name, nil, nil)
}
func (c *Context) Undefined() Expr { return c.intern(Undefined, "", nil, nil) }
func validName(s string) bool {
	if s == "" || s == "undefined" {
		return false
	}
	for i, r := range s {
		if !(r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || i > 0 && r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}
func isNum(e Expr, n int64) bool {
	return e.Kind() == Number && e.n.rat.Cmp(new(big.Rat).SetInt64(n)) == 0
}
func integer(e Expr) (int64, bool) {
	if e.Kind() != Number || !e.n.rat.IsInt() || !e.n.rat.Num().IsInt64() {
		return 0, false
	}
	return e.n.rat.Num().Int64(), true
}
func sorted(es []Expr) {
	sort.Slice(es, func(i, j int) bool { return structuralLess(es[i], es[j]) })
}
func structuralLess(a, b Expr) bool {
	if a.Kind() != b.Kind() {
		return a.Kind() < b.Kind()
	}
	if a.Kind() == Number {
		return a.n.rat.Cmp(b.n.rat) < 0
	}
	if a.Name() != b.Name() {
		return a.Name() < b.Name()
	}
	for i := 0; i < min(len(a.n.args), len(b.n.args)); i++ {
		if a.n.args[i].Equal(b.n.args[i]) {
			continue
		}
		return structuralLess(a.n.args[i], b.n.args[i])
	}
	return len(a.n.args) < len(b.n.args)
}
func (c *Context) Neg(e Expr) Expr    { return c.Mul(c.Int(-1), e) }
func (c *Context) Sub(a, b Expr) Expr { return c.Add(a, c.Neg(b)) }
func (c *Context) Div(a, b Expr) Expr { return c.Mul(a, c.Pow(b, c.Int(-1))) }
func (c *Context) Add(es ...Expr) Expr {
	c.check(es...)
	var flat []Expr
	for _, e := range es {
		if e.Kind() == Undefined {
			return e
		}
		if e.Kind() == Sum {
			flat = append(flat, e.n.args...)
		} else {
			flat = append(flat, e)
		}
	}
	constant := new(big.Rat)
	coeff := map[Expr]*big.Rat{}
	for _, e := range flat {
		if e.Kind() == Number {
			constant.Add(constant, e.n.rat)
			continue
		}
		base := e
		r := big.NewRat(1, 1)
		if e.Kind() == Product && e.n.args[0].Kind() == Number {
			r = e.n.args[0].n.rat
			base = c.Mul(e.n.args[1:]...)
		}
		if coeff[base] == nil {
			coeff[base] = new(big.Rat)
		}
		coeff[base].Add(coeff[base], r)
	}
	out := make([]Expr, 0, len(coeff)+1)
	for base, r := range coeff {
		if r.Sign() != 0 {
			out = append(out, c.Mul(c.Rat(r), base))
		}
	}
	sorted(out)
	if constant.Sign() != 0 {
		out = append([]Expr{c.Rat(constant)}, out...)
	}
	if len(out) == 0 {
		return c.Int(0)
	}
	if len(out) == 1 {
		return out[0]
	}
	return c.intern(Sum, "", nil, out)
}
func (c *Context) Mul(es ...Expr) Expr {
	c.check(es...)
	var flat []Expr
	for _, e := range es {
		if e.Kind() == Undefined {
			return e
		}
		if e.Kind() == Product {
			flat = append(flat, e.n.args...)
		} else {
			flat = append(flat, e)
		}
	}
	r := big.NewRat(1, 1)
	counts := map[Expr]*big.Int{}
	for _, e := range flat {
		if e.Kind() == Number {
			r.Mul(r, e.n.rat)
			continue
		}
		base := e
		n := big.NewInt(1)
		if e.Kind() == Power {
			p := e.n.args[1]
			if p.Kind() == Number && p.n.rat.IsInt() && p.n.rat.Sign() > 0 {
				base = e.n.args[0]
				n = p.n.rat.Num()
			}
		}
		if counts[base] == nil {
			counts[base] = new(big.Int)
		}
		counts[base].Add(counts[base], n)
	}
	if r.Sign() == 0 {
		return c.Int(0)
	}
	out := make([]Expr, 0, len(counts)+1)
	for b, n := range counts {
		if n.Cmp(big.NewInt(1)) == 0 {
			out = append(out, b)
		} else {
			out = append(out, c.Pow(b, c.Rat(new(big.Rat).SetInt(n))))
		}
	}
	sorted(out)
	if r.Cmp(big.NewRat(1, 1)) != 0 || len(out) == 0 {
		out = append([]Expr{c.Rat(r)}, out...)
	}
	if len(out) == 1 {
		return out[0]
	}
	return c.intern(Product, "", nil, out)
}
func (c *Context) Pow(a, b Expr) Expr {
	c.check(a, b)
	if a.Kind() == Undefined || b.Kind() == Undefined {
		return c.Undefined()
	}
	if isNum(b, 0) {
		return c.Int(1)
	}
	if isNum(b, 1) {
		return a
	}
	if isNum(a, 1) {
		return a
	}
	if isNum(a, 0) && b.Kind() == Number {
		if b.n.rat.Sign() < 0 {
			return c.Undefined()
		}
		return a
	}
	if n, ok := integer(b); ok && n >= -MaxExactPower && n <= MaxExactPower && a.Kind() == Number {
		r := a.n.rat
		if n < 0 {
			r = new(big.Rat).Inv(r)
			n = -n
		}
		if n*int64(max(r.Num().BitLen(), r.Denom().BitLen())) > MaxExactPowerBits {
			return c.intern(Power, "", nil, []Expr{a, b})
		}
		p := big.NewInt(n)
		return c.Rat(new(big.Rat).SetFrac(new(big.Int).Exp(r.Num(), p, nil), new(big.Int).Exp(r.Denom(), p, nil)))
	}
	return c.intern(Power, "", nil, []Expr{a, b})
}
func (c *Context) Call(name string, args ...Expr) Expr {
	c.check(args...)
	if !validName(name) {
		panic(newError(ErrorMalformed, "function", "invalid name"))
	}
	for _, a := range args {
		if a.Kind() == Undefined {
			return a
		}
	}
	if len(args) == 1 {
		a := args[0]
		switch name {
		case "sin", "tan":
			if isNum(a, 0) {
				return a
			}
		case "cos", "exp":
			if isNum(a, 0) {
				return c.Int(1)
			}
		case "log":
			if isNum(a, 1) {
				return c.Int(0)
			}
			if isNum(a, 0) {
				return c.Undefined()
			}
		case "sqrt":
			return c.Pow(a, c.Rat(big.NewRat(1, 2)))
		case "abs":
			if a.Kind() == Number {
				return c.Rat(new(big.Rat).Abs(a.n.rat))
			}
		}
	}
	return c.intern(Function, name, nil, args)
}
func format(e Expr) string {
	n := e.n
	switch n.kind {
	case Number:
		return n.rat.RatString()
	case Symbol:
		return n.name
	case Undefined:
		return "undefined"
	case Sum, Product:
		sep := " + "
		if n.kind == Product {
			sep = "*"
		}
		s := make([]string, len(n.args))
		for i, a := range n.args {
			s[i] = a.String()
			if n.kind == Product && a.Kind() == Sum {
				s[i] = "(" + s[i] + ")"
			}
		}
		return strings.Join(s, sep)
	case Power:
		a, b := n.args[0], n.args[1]
		x, y := a.String(), b.String()
		if a.Kind() != Symbol && !(a.Kind() == Number && a.n.rat.IsInt() && a.n.rat.Sign() >= 0) {
			x = "(" + x + ")"
		}
		if b.Kind() != Symbol && !(b.Kind() == Number && b.n.rat.IsInt() && b.n.rat.Sign() >= 0) {
			y = "(" + y + ")"
		}
		return x + "^" + y
	case Function:
		s := make([]string, len(n.args))
		for i, a := range n.args {
			s[i] = a.String()
		}
		return n.name + "(" + strings.Join(s, ", ") + ")"
	}
	return strconv.Itoa(int(n.kind))
}
