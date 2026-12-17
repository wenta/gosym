// Package gosym implements exact symbolic mathematics in pure Go.
package gosym

import (
	"math/big"
	"sort"
	"strconv"
	"strings"
	"sync"
)

const Version = "0.1.0"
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
	Constant
	Binder
	NonCommProduct
)

// Canonical symbolic constant names.
const (
	ConstPi              = "pi"
	ConstE               = "E"
	ConstI               = "I"
	ConstInfinity        = "oo"
	ConstNegInfinity     = "-oo"
	ConstComplexInfinity = "zoo"
)

type node struct {
	id     uint64
	hash   uint64
	kind   Kind
	name   string
	intVal *big.Int // non-nil for exact integer Number nodes
	rat    *big.Rat // non-nil for non-integer rational Number nodes (denom > 1)
	args   []Expr
	owner  *Context
	text   string
	once   sync.Once
}

func (n *node) ratView() *big.Rat {
	if n.rat != nil {
		return n.rat
	}
	if n.intVal != nil {
		return new(big.Rat).SetInt(n.intVal)
	}
	return nil
}

func (n *node) numSign() int {
	if n.intVal != nil {
		return n.intVal.Sign()
	}
	if n.rat != nil {
		return n.rat.Sign()
	}
	return 0
}

func (n *node) numBitLen() int {
	if n.intVal != nil {
		return n.intVal.BitLen()
	}
	if n.rat != nil {
		return max(n.rat.Num().BitLen(), n.rat.Denom().BitLen())
	}
	return 0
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

// IsInteger reports whether e is an exact integer Number node.
func (e Expr) IsInteger() bool {
	return e.Kind() == Number && e.n.intVal != nil
}

// BigInt returns a defensive copy of the exact integer value if e is an integer.
func (e Expr) BigInt() (*big.Int, bool) {
	if !e.IsInteger() {
		return nil, false
	}
	return new(big.Int).Set(e.n.intVal), true
}

// Int64 returns the exact int64 value if e is an integer that fits in int64.
func (e Expr) Int64() (int64, bool) {
	if !e.IsInteger() || !e.n.intVal.IsInt64() {
		return 0, false
	}
	return e.n.intVal.Int64(), true
}

// Rational returns a defensive copy of e's exact rational value if e is a Number.
func (e Expr) Rational() (*big.Rat, bool) {
	if e.Kind() != Number {
		return nil, false
	}
	if e.n.intVal != nil {
		return new(big.Rat).SetInt(e.n.intVal), true
	}
	return new(big.Rat).Set(e.n.rat), true
}
func (e Expr) Equal(other Expr) bool { return e.n != nil && e.n == other.n }

// Context owns an interned expression DAG and context-local symbol assumptions.
// Safe for concurrent use. Create a fresh Context for a bounded workload;
// nodes live until its Context is freed.
type Context struct {
	mu          sync.Mutex
	nodes       map[uint64][]*node
	next        uint64
	count       int
	assumptions map[Expr]*factSet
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
func (c *Context) intern(k Kind, name string, iv *big.Int, r *big.Rat, args []Expr) Expr {
	hash := structuralHash(k, name, iv, r, args)
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, n := range c.nodes[hash] {
		if sameNode(n, k, name, iv, r, args) {
			return Expr{n}
		}
	}
	if c.nodes == nil {
		c.nodes = make(map[uint64][]*node)
	}
	c.next++
	n := &node{id: c.next, hash: hash, kind: k, name: name, intVal: iv, rat: r, args: append([]Expr(nil), args...), owner: c}
	c.nodes[hash] = append(c.nodes[hash], n)
	c.count++
	return Expr{n}
}

const hashOffset64 = 14695981039346656037
const hashPrime64 = 1099511628211

var bigOne = big.NewInt(1)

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
func structuralHash(k Kind, name string, iv *big.Int, r *big.Rat, args []Expr) uint64 {
	h := hashByte(hashOffset64, byte(k))
	h = hashBytes(h, []byte(name))
	if iv != nil {
		h = hashByte(h, 1)
		h = hashBigInt(h, iv)
		h = hashBigInt(h, bigOne)
	} else if r != nil {
		h = hashByte(h, 1)
		h = hashBigInt(h, r.Num())
		h = hashBigInt(h, r.Denom())
	} else {
		h = hashByte(h, 0)
	}
	h = hashUint64(h, uint64(len(args)))
	for _, a := range args {
		h = hashUint64(h, a.n.hash)
	}
	return h
}
func sameNode(n *node, k Kind, name string, iv *big.Int, r *big.Rat, args []Expr) bool {
	if n.kind != k || n.name != name || (n.intVal == nil) != (iv == nil) || (n.rat == nil) != (r == nil) || len(n.args) != len(args) {
		return false
	}
	if iv != nil && n.intVal.Cmp(iv) != 0 {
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

func (c *Context) Int(v int64) Expr {
	return c.intern(Number, "", big.NewInt(v), nil, nil)
}

func (c *Context) BigInt(n *big.Int) Expr {
	if n == nil {
		panic(newError(ErrorMalformed, "integer", "nil value"))
	}
	return c.intern(Number, "", new(big.Int).Set(n), nil, nil)
}

func (c *Context) Rat(r *big.Rat) Expr {
	if r == nil {
		panic(newError(ErrorMalformed, "rational", "nil value"))
	}
	if r.IsInt() {
		return c.intern(Number, "", new(big.Int).Set(r.Num()), nil, nil)
	}
	return c.intern(Number, "", nil, new(big.Rat).Set(r), nil)
}

func (c *Context) Symbol(name string) Expr {
	if !validSymbolName(name) {
		panic(newError(ErrorMalformed, "symbol", "invalid name"))
	}
	return c.intern(Symbol, name, nil, nil, nil)
}

func (c *Context) Undefined() Expr   { return c.intern(Undefined, "", nil, nil, nil) }
func (c *Context) NaN() Expr         { return c.Undefined() }
func (c *Context) Pi() Expr          { return c.intern(Constant, ConstPi, nil, nil, nil) }
func (c *Context) E() Expr           { return c.intern(Constant, ConstE, nil, nil, nil) }
func (c *Context) I() Expr           { return c.intern(Constant, ConstI, nil, nil, nil) }
func (c *Context) Infinity() Expr    { return c.intern(Constant, ConstInfinity, nil, nil, nil) }
func (c *Context) NegInfinity() Expr { return c.intern(Constant, ConstNegInfinity, nil, nil, nil) }
func (c *Context) ComplexInfinity() Expr {
	return c.intern(Constant, ConstComplexInfinity, nil, nil, nil)
}

// Bind constructs a binder expression (e.g. "lambda", "sum", "integral")
// binding the symbol bound over body.
func (c *Context) Bind(kindName string, bound, body Expr) Expr {
	c.check(bound, body)
	if !validName(kindName) {
		panic(newError(ErrorMalformed, "binder", "invalid binder name"))
	}
	if bound.Kind() != Symbol {
		panic(newError(ErrorMalformed, "binder", "bound variable must be a symbol"))
	}
	return c.intern(Binder, kindName, nil, nil, []Expr{bound, body})
}

// Lambda constructs a lambda abstraction binding param over body.
func (c *Context) Lambda(param, body Expr) Expr {
	return c.Bind("lambda", param, body)
}

// NonCommMul constructs an order-preserving noncommutative product, separated
// from commutative scalar multiplication. Scalar rational factors are combined
// at the front while non-scalar factors strictly retain their given order.
func (c *Context) NonCommMul(es ...Expr) Expr {
	c.check(es...)
	var flat []Expr
	for _, e := range es {
		if e.Kind() == Undefined {
			return e
		}
		if e.Kind() == NonCommProduct {
			flat = append(flat, e.n.args...)
		} else {
			flat = append(flat, e)
		}
	}
	r := big.NewRat(1, 1)
	var factors []Expr
	for _, e := range flat {
		if e.Kind() == Number {
			r.Mul(r, e.n.ratView())
			continue
		}
		factors = append(factors, e)
	}
	if r.Sign() == 0 {
		return c.Int(0)
	}
	if len(factors) == 0 {
		return c.Rat(r)
	}
	if r.Cmp(big.NewRat(1, 1)) == 0 {
		if len(factors) == 1 {
			return factors[0]
		}
		return c.intern(NonCommProduct, "", nil, nil, factors)
	}
	out := make([]Expr, 0, len(factors)+1)
	out = append(out, c.Rat(r))
	out = append(out, factors...)
	return c.intern(NonCommProduct, "", nil, nil, out)
}

// AlphaEqual reports whether a and b are structurally equal modulo consistent
// renaming of bound variables in Binder expressions.
func (c *Context) AlphaEqual(a, b Expr) bool {
	c.check(a, b)
	return alphaEqual(a, b, nil, nil, 0)
}

func alphaEqual(a, b Expr, envA, envB map[Expr]int, depth int) bool {
	if len(envA) == 0 && len(envB) == 0 && a.Equal(b) {
		return true
	}
	if a.Kind() != b.Kind() || a.Name() != b.Name() {
		if a.Kind() == Symbol && b.Kind() == Symbol {
			da, okA := envA[a]
			db, okB := envB[b]
			if okA || okB {
				return okA && okB && da == db
			}
			return a.Equal(b)
		}
		return false
	}
	switch a.Kind() {
	case Number, Constant, Undefined:
		return a.Equal(b)
	case Symbol:
		da, okA := envA[a]
		db, okB := envB[b]
		if okA || okB {
			return okA && okB && da == db
		}
		return a.Equal(b)
	case Binder:
		if len(a.n.args) != 2 || len(b.n.args) != 2 {
			return false
		}
		nextA := make(map[Expr]int, len(envA)+1)
		for k, v := range envA {
			nextA[k] = v
		}
		nextB := make(map[Expr]int, len(envB)+1)
		for k, v := range envB {
			nextB[k] = v
		}
		nextA[a.n.args[0]] = depth + 1
		nextB[b.n.args[0]] = depth + 1
		return alphaEqual(a.n.args[1], b.n.args[1], nextA, nextB, depth+1)
	default:
		if len(a.n.args) != len(b.n.args) {
			return false
		}
		if a.Kind() == Sum || a.Kind() == Product {
			used := make([]bool, len(b.n.args))
			var matchComm func(int) bool
			matchComm = func(i int) bool {
				if i == len(a.n.args) {
					return true
				}
				for j := range b.n.args {
					if used[j] {
						continue
					}
					if alphaEqual(a.n.args[i], b.n.args[j], envA, envB, depth) {
						used[j] = true
						if matchComm(i + 1) {
							return true
						}
						used[j] = false
					}
				}
				return false
			}
			return matchComm(0)
		}
		for i := range a.n.args {
			if !alphaEqual(a.n.args[i], b.n.args[i], envA, envB, depth) {
				return false
			}
		}
		return true
	}
}

func isReservedConstantName(s string) bool {
	switch s {
	case "undefined", "nan", ConstPi, ConstE, ConstI, ConstInfinity, ConstComplexInfinity:
		return true
	default:
		return false
	}
}

func validConstantName(s string) bool {
	switch s {
	case ConstPi, ConstE, ConstI, ConstInfinity, ConstNegInfinity, ConstComplexInfinity:
		return true
	default:
		return false
	}
}

func validSymbolName(s string) bool {
	if isReservedConstantName(s) {
		return false
	}
	return validName(s)
}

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

func isInfinity(e Expr) bool {
	if e.Kind() != Constant {
		return false
	}
	return e.n.name == ConstInfinity || e.n.name == ConstNegInfinity || e.n.name == ConstComplexInfinity
}

func isKnownFiniteConstant(e Expr) bool {
	if e.Kind() == Number {
		return true
	}
	return e.Kind() == Constant && !isInfinity(e)
}

func isNum(e Expr, n int64) bool {
	return e.Kind() == Number && e.n.intVal != nil && e.n.intVal.IsInt64() && e.n.intVal.Int64() == n
}

func integer(e Expr) (int64, bool) {
	return e.Int64()
}

func sorted(es []Expr) {
	sort.Slice(es, func(i, j int) bool { return structuralLess(es[i], es[j]) })
}

func structuralLess(a, b Expr) bool {
	if a.Kind() != b.Kind() {
		return a.Kind() < b.Kind()
	}
	if a.Kind() == Number {
		if a.n.intVal != nil && b.n.intVal != nil {
			return a.n.intVal.Cmp(b.n.intVal) < 0
		}
		return a.n.ratView().Cmp(b.n.ratView()) < 0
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
	var posInf, negInf, complexInf int
	var nonInf []Expr
	for _, e := range flat {
		if isInfinity(e) {
			switch e.n.name {
			case ConstInfinity:
				posInf++
			case ConstNegInfinity:
				negInf++
			case ConstComplexInfinity:
				complexInf++
			}
			continue
		}
		nonInf = append(nonInf, e)
	}
	if posInf > 0 || negInf > 0 || complexInf > 0 {
		if complexInf > 1 || (complexInf > 0 && (posInf > 0 || negInf > 0)) {
			return c.Undefined()
		}
		if posInf > 0 && negInf > 0 {
			return c.Undefined()
		}
		var inf Expr
		switch {
		case complexInf > 0:
			inf = c.ComplexInfinity()
		case posInf > 0:
			inf = c.Infinity()
		default:
			inf = c.NegInfinity()
		}
		var unknown []Expr
		for _, e := range nonInf {
			if !isKnownFiniteConstant(e) {
				unknown = append(unknown, e)
			}
		}
		if len(unknown) == 0 {
			return inf
		}
		// Keep unknown-finiteness terms alongside the single infinity.
		unknown = append(unknown, inf)
		sorted(unknown)
		return c.intern(Sum, "", nil, nil, unknown)
	}

	constant := new(big.Rat)
	coeff := map[Expr]*big.Rat{}
	for _, e := range nonInf {
		if e.Kind() == Number {
			constant.Add(constant, e.n.ratView())
			continue
		}
		base := e
		r := big.NewRat(1, 1)
		if e.Kind() == Product && e.n.args[0].Kind() == Number {
			r = e.n.args[0].n.ratView()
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
	return c.intern(Sum, "", nil, nil, out)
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
	hasInf := false
	infComplex := false
	infSign := 1
	for _, e := range flat {
		if e.Kind() == Number {
			r.Mul(r, e.n.ratView())
			continue
		}
		if isInfinity(e) {
			hasInf = true
			switch e.n.name {
			case ConstNegInfinity:
				infSign = -infSign
			case ConstComplexInfinity:
				infComplex = true
			}
			continue
		}
		base := e
		n := bigOne
		if e.Kind() == Power {
			p := e.n.args[1]
			if p.IsInteger() && p.n.intVal.Sign() > 0 {
				base = e.n.args[0]
				n = p.n.intVal
			}
		}
		if counts[base] == nil {
			counts[base] = new(big.Int)
		}
		counts[base].Add(counts[base], n)
	}
	if r.Sign() == 0 {
		if hasInf {
			return c.Undefined()
		}
		return c.Int(0)
	}

	// Reduce integer powers of I cleanly (I^2 = -1, I^3 = -I, I^4 = 1).
	iNode := c.I()
	if n, ok := counts[iNode]; ok {
		rem := new(big.Int).Mod(n, big.NewInt(4)).Int64()
		switch rem {
		case 0:
			delete(counts, iNode)
		case 1:
			counts[iNode] = big.NewInt(1)
		case 2:
			delete(counts, iNode)
			r.Neg(r)
		case 3:
			counts[iNode] = big.NewInt(1)
			r.Neg(r)
		}
	}

	if hasInf {
		// Absorb finite numeric sign and known positive finite constants (pi, E).
		if r.Sign() < 0 {
			infSign = -infSign
		}
		for b := range counts {
			if b.Kind() == Constant && (b.n.name == ConstPi || b.n.name == ConstE) {
				delete(counts, b)
			}
			if infComplex && b.Kind() == Constant && b.n.name == ConstI {
				delete(counts, b)
			}
		}
		if len(counts) == 0 {
			if infComplex {
				return c.ComplexInfinity()
			}
			if infSign < 0 {
				return c.NegInfinity()
			}
			return c.Infinity()
		}
		out := make([]Expr, 0, len(counts)+2)
		for b, n := range counts {
			if n.Cmp(bigOne) == 0 {
				out = append(out, b)
			} else {
				out = append(out, c.Pow(b, c.BigInt(n)))
			}
		}
		if infComplex {
			out = append(out, c.ComplexInfinity())
			sorted(out)
			return c.intern(Product, "", nil, nil, out)
		}
		out = append(out, c.Infinity())
		sorted(out)
		if infSign < 0 {
			out = append([]Expr{c.Int(-1)}, out...)
		}
		return c.intern(Product, "", nil, nil, out)
	}

	out := make([]Expr, 0, len(counts)+1)
	for b, n := range counts {
		if n.Cmp(bigOne) == 0 {
			out = append(out, b)
		} else {
			out = append(out, c.Pow(b, c.BigInt(n)))
		}
	}
	sorted(out)
	if r.Cmp(big.NewRat(1, 1)) != 0 || len(out) == 0 {
		out = append([]Expr{c.Rat(r)}, out...)
	}
	if len(out) == 1 {
		return out[0]
	}
	return c.intern(Product, "", nil, nil, out)
}

func (c *Context) Pow(a, b Expr) Expr {
	c.check(a, b)
	if a.Kind() == Undefined || b.Kind() == Undefined {
		return c.Undefined()
	}
	if isNum(b, 0) {
		if isInfinity(a) {
			return c.Undefined()
		}
		return c.Int(1)
	}
	if isNum(b, 1) {
		return a
	}
	if isNum(a, 1) {
		if isInfinity(b) {
			return c.Undefined()
		}
		return a
	}
	if isNum(a, 0) {
		if b.Kind() == Number {
			if b.n.numSign() < 0 {
				return c.Undefined()
			}
			return a
		}
		if isInfinity(b) {
			if b.n.name == ConstInfinity {
				return a
			}
			return c.Undefined()
		}
	}
	// Exact integer powers of I.
	if a.Kind() == Constant && a.n.name == ConstI && b.IsInteger() {
		rem := new(big.Int).Mod(b.n.intVal, big.NewInt(4)).Int64()
		switch rem {
		case 0:
			return c.Int(1)
		case 1:
			return a
		case 2:
			return c.Int(-1)
		case 3:
			return c.Neg(a)
		}
	}
	// Exact integer powers of infinities.
	if isInfinity(a) && b.IsInteger() {
		if b.n.intVal.Sign() < 0 {
			return c.Int(0)
		}
		if a.n.name == ConstNegInfinity {
			if b.n.intVal.Bit(0) == 0 {
				return c.Infinity()
			}
			return c.NegInfinity()
		}
		return a
	}
	// Rational base raised to infinity.
	if a.Kind() == Number && isInfinity(b) {
		if b.n.name == ConstComplexInfinity {
			return c.Undefined()
		}
		av := a.n.ratView()
		cmpOne := av.Cmp(big.NewRat(1, 1))
		cmpNegOne := av.Cmp(big.NewRat(-1, 1))
		if b.n.name == ConstInfinity {
			if cmpOne > 0 {
				return c.Infinity()
			}
			if cmpOne < 0 && cmpNegOne > 0 {
				return c.Int(0)
			}
			return c.Undefined()
		}
		// b == -oo
		if cmpOne > 0 {
			return c.Int(0)
		}
		if av.Sign() > 0 && cmpOne < 0 {
			return c.Infinity()
		}
		return c.Undefined()
	}

	if n, ok := integer(b); ok && n >= -MaxExactPower && n <= MaxExactPower && a.Kind() == Number {
		r := a.n.ratView()
		if n < 0 {
			r = new(big.Rat).Inv(r)
			n = -n
		}
		if n*int64(max(r.Num().BitLen(), r.Denom().BitLen())) > MaxExactPowerBits {
			return c.intern(Power, "", nil, nil, []Expr{a, b})
		}
		p := big.NewInt(n)
		return c.Rat(new(big.Rat).SetFrac(new(big.Int).Exp(r.Num(), p, nil), new(big.Int).Exp(r.Denom(), p, nil)))
	}
	return c.intern(Power, "", nil, nil, []Expr{a, b})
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
		case "sin":
			if isNum(a, 0) || (a.Kind() == Constant && a.n.name == ConstPi) {
				return c.Int(0)
			}
			if a.Equal(c.Mul(c.Rat(big.NewRat(1, 2)), c.Pi())) {
				return c.Int(1)
			}
			if a.Equal(c.Mul(c.Rat(big.NewRat(-1, 2)), c.Pi())) {
				return c.Int(-1)
			}
			if isInfinity(a) {
				return c.Undefined()
			}
		case "tan":
			if isNum(a, 0) || (a.Kind() == Constant && a.n.name == ConstPi) {
				return c.Int(0)
			}
			if a.Equal(c.Mul(c.Rat(big.NewRat(1, 4)), c.Pi())) {
				return c.Int(1)
			}
			if a.Equal(c.Mul(c.Rat(big.NewRat(-1, 4)), c.Pi())) {
				return c.Int(-1)
			}
			if a.Equal(c.Mul(c.Rat(big.NewRat(1, 2)), c.Pi())) || a.Equal(c.Mul(c.Rat(big.NewRat(-1, 2)), c.Pi())) {
				return c.Undefined()
			}
			if isInfinity(a) {
				return c.Undefined()
			}
		case "cos":
			if isNum(a, 0) {
				return c.Int(1)
			}
			if a.Kind() == Constant && a.n.name == ConstPi {
				return c.Int(-1)
			}
			if a.Equal(c.Mul(c.Rat(big.NewRat(1, 2)), c.Pi())) || a.Equal(c.Mul(c.Rat(big.NewRat(-1, 2)), c.Pi())) {
				return c.Int(0)
			}
			if isInfinity(a) {
				return c.Undefined()
			}
		case "sinh", "tanh", "asin", "atan", "asinh", "atanh":
			if isNum(a, 0) {
				return c.Int(0)
			}
			if name == "atan" && isNum(a, 1) {
				return c.Mul(c.Rat(big.NewRat(1, 4)), c.Pi())
			}
			if name == "atan" && isNum(a, -1) {
				return c.Mul(c.Rat(big.NewRat(-1, 4)), c.Pi())
			}
		case "cosh":
			if isNum(a, 0) {
				return c.Int(1)
			}
		case "acos", "acosh":
			if isNum(a, 1) {
				return c.Int(0)
			}
		case "exp":
			if isNum(a, 0) {
				return c.Int(1)
			}
			if a.Equal(c.Mul(c.I(), c.Pi())) {
				return c.Int(-1)
			}
			if a.Equal(c.Mul(c.Int(2), c.I(), c.Pi())) {
				return c.Int(1)
			}
			if a.Equal(c.Mul(c.Rat(big.NewRat(1, 2)), c.I(), c.Pi())) {
				return c.I()
			}
			if a.Equal(c.Mul(c.Rat(big.NewRat(-1, 2)), c.I(), c.Pi())) {
				return c.Neg(c.I())
			}
			if a.Kind() == Constant {
				switch a.n.name {
				case ConstInfinity:
					return c.Infinity()
				case ConstNegInfinity:
					return c.Int(0)
				case ConstComplexInfinity:
					return c.Undefined()
				}
			}
		case "log":
			if isNum(a, 1) {
				return c.Int(0)
			}
			if isNum(a, 0) {
				return c.Undefined()
			}
			if a.Kind() == Constant {
				switch a.n.name {
				case ConstE:
					return c.Int(1)
				case ConstInfinity:
					return c.Infinity()
				case ConstComplexInfinity:
					return c.Undefined()
				}
			}
		case "sqrt":
			return c.Pow(a, c.Rat(big.NewRat(1, 2)))
		case "abs":
			if a.Kind() == Number {
				return c.Rat(new(big.Rat).Abs(a.n.ratView()))
			}
			if a.Kind() == Constant {
				switch a.n.name {
				case ConstPi, ConstE:
					return a
				case ConstI:
					return c.Int(1)
				case ConstInfinity, ConstNegInfinity, ConstComplexInfinity:
					return c.Infinity()
				}
			}
		}
	}
	return c.intern(Function, name, nil, nil, args)
}

func format(e Expr) string {
	n := e.n
	switch n.kind {
	case Number:
		if n.intVal != nil {
			return n.intVal.String()
		}
		return n.rat.RatString()
	case Symbol, Constant:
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
		if !isAtomicPowerOperand(a) {
			x = "(" + x + ")"
		}
		if !isAtomicPowerOperand(b) {
			y = "(" + y + ")"
		}
		return x + "^" + y
	case Function:
		s := make([]string, len(n.args))
		for i, a := range n.args {
			s[i] = a.String()
		}
		return n.name + "(" + strings.Join(s, ", ") + ")"
	case Binder:
		return n.name + "(" + n.args[0].String() + ", " + n.args[1].String() + ")"
	case NonCommProduct:
		s := make([]string, len(n.args))
		for i, a := range n.args {
			s[i] = a.String()
		}
		return "ncmul(" + strings.Join(s, ", ") + ")"
	}
	return strconv.Itoa(int(n.kind))
}

func isAtomicPowerOperand(e Expr) bool {
	switch e.Kind() {
	case Symbol:
		return true
	case Constant:
		return e.n.name != ConstNegInfinity
	case Number:
		return e.IsInteger() && e.n.intVal.Sign() >= 0
	default:
		return false
	}
}
