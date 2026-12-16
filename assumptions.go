package gosym

import "math/big"

// TriState represents three-valued Kleene logic for mathematical properties.
type TriState uint8

const (
	Unknown TriState = iota
	True
	False
)

func (t TriState) String() string {
	switch t {
	case True:
		return "true"
	case False:
		return "false"
	default:
		return "unknown"
	}
}

func (t TriState) Not() TriState {
	switch t {
	case True:
		return False
	case False:
		return True
	default:
		return Unknown
	}
}

func (t TriState) And(other TriState) TriState {
	if t == False || other == False {
		return False
	}
	if t == True && other == True {
		return True
	}
	return Unknown
}

func (t TriState) Or(other TriState) TriState {
	if t == True || other == True {
		return True
	}
	if t == False && other == False {
		return False
	}
	return Unknown
}

// Property identifies a mathematical domain or sign/parity predicate.
// By convention, PropReal and PropComplex denote finite real/complex values,
// and PropPositive/PropNegative denote finite positive/negative real values,
// so Positive => Real => Complex => Finite holds universally.
type Property uint8

const (
	PropFinite Property = iota
	PropInteger
	PropRational
	PropReal
	PropComplex
	PropZero
	PropNonzero
	PropPositive
	PropNegative
	PropEven
	PropOdd
	propCount
)

func (p Property) String() string {
	switch p {
	case PropFinite:
		return "finite"
	case PropInteger:
		return "integer"
	case PropRational:
		return "rational"
	case PropReal:
		return "real"
	case PropComplex:
		return "complex"
	case PropZero:
		return "zero"
	case PropNonzero:
		return "nonzero"
	case PropPositive:
		return "positive"
	case PropNegative:
		return "negative"
	case PropEven:
		return "even"
	case PropOdd:
		return "odd"
	default:
		return "unknown"
	}
}

// Fact asserts that a symbol satisfies (Value == True) or does not satisfy
// (Value == False) a Property.
type Fact struct {
	Property Property
	Value    TriState
}

// Is constructs a positive assumption fact (Property is True).
func Is(p Property) Fact { return Fact{Property: p, Value: True} }

// Not constructs a negative assumption fact (Property is False).
func Not(p Property) Fact { return Fact{Property: p, Value: False} }

type factSet struct {
	vals [propCount]TriState
}

func (f *factSet) clone() *factSet {
	if f == nil {
		return &factSet{}
	}
	cp := *f
	return &cp
}

func (f *factSet) get(p Property) TriState {
	if f == nil || p >= propCount {
		return Unknown
	}
	return f.vals[p]
}

func (f *factSet) set(p Property, v TriState) (changed bool, err error) {
	if p >= propCount {
		return false, newError(ErrorMalformed, "assume", "invalid property")
	}
	if v == Unknown {
		return false, nil
	}
	cur := f.vals[p]
	if cur != Unknown {
		if cur != v {
			return false, errorf(ErrorMalformed, "assume", "inconsistent assumptions for %s: cannot be both %s and %s", p, cur, v)
		}
		return false, nil
	}
	f.vals[p] = v
	return true, nil
}

// apply adds facts to a copy of f and computes the deductive closure, returning
// an error if any contradiction is derived.
func (f *factSet) apply(facts ...Fact) (*factSet, error) {
	next := f.clone()
	for _, fact := range facts {
		if fact.Value == Unknown {
			return nil, newError(ErrorMalformed, "assume", "fact value must be True or False")
		}
		if _, err := next.set(fact.Property, fact.Value); err != nil {
			return nil, err
		}
	}
	if err := next.close(); err != nil {
		return nil, err
	}
	return next, nil
}

func (f *factSet) close() error {
	// Forward implications: a == True => b == val.
	type rule struct {
		a   Property
		b   Property
		val TriState
	}
	implications := []rule{
		{PropEven, PropInteger, True},
		{PropEven, PropOdd, False},
		{PropOdd, PropInteger, True},
		{PropOdd, PropEven, False},
		{PropOdd, PropNonzero, True},
		{PropInteger, PropRational, True},
		{PropRational, PropReal, True},
		{PropReal, PropComplex, True},
		{PropReal, PropFinite, True},
		{PropComplex, PropFinite, True},
		{PropPositive, PropReal, True},
		{PropPositive, PropNonzero, True},
		{PropPositive, PropNegative, False},
		{PropNegative, PropReal, True},
		{PropNegative, PropNonzero, True},
		{PropNegative, PropPositive, False},
		{PropZero, PropInteger, True},
		{PropZero, PropEven, True},
		{PropZero, PropNonzero, False},
		{PropZero, PropPositive, False},
		{PropZero, PropNegative, False},
		{PropNonzero, PropZero, False},
	}

	for {
		changed := false
		for _, r := range implications {
			if f.vals[r.a] == True {
				c, err := f.set(r.b, r.val)
				if err != nil {
					return err
				}
				changed = changed || c
			}
			// Contrapositive: if b == !val, then a == False.
			if f.vals[r.b] == r.val.Not() {
				c, err := f.set(r.a, False)
				if err != nil {
					return err
				}
				changed = changed || c
			}
		}

		// Zero and Nonzero are complementary for finite/defined values, and
		// Nonzero == False implies Zero == True when Finite == True.
		if f.vals[PropNonzero] == False && f.vals[PropFinite] == True {
			c, err := f.set(PropZero, True)
			if err != nil {
				return err
			}
			changed = changed || c
		}
		// Zero == False => Nonzero == True.
		if f.vals[PropZero] == False {
			c, err := f.set(PropNonzero, True)
			if err != nil {
				return err
			}
			changed = changed || c
		}

		// Parity completeness over integers.
		if f.vals[PropInteger] == True {
			if f.vals[PropEven] == False {
				c, err := f.set(PropOdd, True)
				if err != nil {
					return err
				}
				changed = changed || c
			}
			if f.vals[PropOdd] == False {
				c, err := f.set(PropEven, True)
				if err != nil {
					return err
				}
				changed = changed || c
			}
		}

		// Trichotomy over reals: real => positive | negative | zero.
		if f.vals[PropReal] == True {
			if f.vals[PropPositive] == False && f.vals[PropNegative] == False {
				c, err := f.set(PropZero, True)
				if err != nil {
					return err
				}
				changed = changed || c
			}
			if f.vals[PropPositive] == False && f.vals[PropNonzero] == True {
				c, err := f.set(PropNegative, True)
				if err != nil {
					return err
				}
				changed = changed || c
			}
			if f.vals[PropNegative] == False && f.vals[PropNonzero] == True {
				c, err := f.set(PropPositive, True)
				if err != nil {
					return err
				}
				changed = changed || c
			}
		}

		if !changed {
			return nil
		}
	}
}

// Assume attaches consistent domain/sign/parity facts to sym within c.
// Assumptions are strictly local to c and never leak to other contexts.
func (c *Context) Assume(sym Expr, facts ...Fact) error {
	c.check(sym)
	if sym.Kind() != Symbol {
		return newError(ErrorMalformed, "assume", "assumptions can only be attached to symbols")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	next, err := c.assumptions[sym].apply(facts...)
	if err != nil {
		return err
	}
	if c.assumptions == nil {
		c.assumptions = make(map[Expr]*factSet)
	}
	c.assumptions[sym] = next
	return nil
}

// SymbolWith creates or retrieves a symbol in c and attaches facts to it.
func (c *Context) SymbolWith(name string, facts ...Fact) (Expr, error) {
	if !validSymbolName(name) {
		return Expr{}, newError(ErrorMalformed, "symbol", "invalid name")
	}
	sym := c.Symbol(name)
	if len(facts) > 0 {
		if err := c.Assume(sym, facts...); err != nil {
			return Expr{}, err
		}
	}
	return sym, nil
}

// Ask queries a tri-state property of e using c's context-local assumptions.
func (c *Context) Ask(e Expr, prop Property) TriState {
	c.check(e)
	return c.askWith(e, prop, nil)
}

// Scope holds temporary assumptions layered over a Context (or parent Scope)
// without mutating the parent.
type Scope struct {
	c      *Context
	parent *Scope
	local  map[Expr]*factSet
}

// NewScope creates an isolated assumption scope backed by c.
func (c *Context) NewScope() *Scope {
	return &Scope{c: c, local: make(map[Expr]*factSet)}
}

// WithAssumptions creates a new Scope with facts attached to sym.
func (c *Context) WithAssumptions(sym Expr, facts ...Fact) (*Scope, error) {
	s := c.NewScope()
	if err := s.Assume(sym, facts...); err != nil {
		return nil, err
	}
	return s, nil
}

// Child creates a nested assumption scope inheriting s's assumptions.
func (s *Scope) Child() *Scope {
	return &Scope{c: s.c, parent: s, local: make(map[Expr]*factSet)}
}

// Assume attaches consistent facts to sym within s (without modifying parent
// scopes or the underlying Context).
func (s *Scope) Assume(sym Expr, facts ...Fact) error {
	s.c.check(sym)
	if sym.Kind() != Symbol {
		return newError(ErrorMalformed, "assume", "assumptions can only be attached to symbols")
	}
	base := s.lookup(sym)
	next, err := base.apply(facts...)
	if err != nil {
		return err
	}
	if s.local == nil {
		s.local = make(map[Expr]*factSet)
	}
	s.local[sym] = next
	return nil
}

// Ask queries a tri-state property of e under s's scoped assumptions.
func (s *Scope) Ask(e Expr, prop Property) TriState {
	s.c.check(e)
	return s.c.askWith(e, prop, s)
}

func (s *Scope) lookup(sym Expr) *factSet {
	for cur := s; cur != nil; cur = cur.parent {
		if fs, ok := cur.local[sym]; ok {
			return fs
		}
	}
	s.c.mu.Lock()
	defer s.c.mu.Unlock()
	return s.c.assumptions[sym]
}

func (c *Context) lookupFacts(sym Expr, s *Scope) *factSet {
	if s != nil {
		return s.lookup(sym)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.assumptions[sym]
}

func (c *Context) askWith(e Expr, prop Property, s *Scope) TriState {
	if prop >= propCount {
		return Unknown
	}
	switch e.Kind() {
	case Undefined, Invalid:
		return Unknown
	case Number:
		return askNumber(e, prop)
	case Constant:
		return askConstant(e.n.name, prop)
	case Symbol:
		return c.lookupFacts(e, s).get(prop)
	case Sum:
		return c.askSum(e.n.args, prop, s)
	case Product:
		return c.askProduct(e.n.args, prop, s)
	case Power:
		return c.askPower(e.n.args[0], e.n.args[1], prop, s)
	case Function:
		return c.askFunction(e.n.name, e.n.args, prop, s)
	default:
		return Unknown
	}
}

func askNumber(e Expr, prop Property) TriState {
	sign := e.n.numSign()
	isInt := e.IsInteger()
	switch prop {
	case PropFinite, PropComplex, PropReal, PropRational:
		return True
	case PropInteger:
		if isInt {
			return True
		}
		return False
	case PropZero:
		if sign == 0 {
			return True
		}
		return False
	case PropNonzero:
		if sign != 0 {
			return True
		}
		return False
	case PropPositive:
		if sign > 0 {
			return True
		}
		return False
	case PropNegative:
		if sign < 0 {
			return True
		}
		return False
	case PropEven:
		if !isInt {
			return False
		}
		if e.n.intVal.Bit(0) == 0 {
			return True
		}
		return False
	case PropOdd:
		if !isInt {
			return False
		}
		if e.n.intVal.Bit(0) == 1 {
			return True
		}
		return False
	default:
		return Unknown
	}
}

func askConstant(name string, prop Property) TriState {
	switch name {
	case ConstPi, ConstE:
		switch prop {
		case PropFinite, PropComplex, PropReal, PropNonzero, PropPositive:
			return True
		default:
			return False
		}
	case ConstI:
		switch prop {
		case PropFinite, PropComplex, PropNonzero:
			return True
		default:
			return False
		}
	case ConstInfinity, ConstNegInfinity, ConstComplexInfinity:
		if prop == PropNonzero {
			return True
		}
		return False
	default:
		return Unknown
	}
}

func (c *Context) allTrue(args []Expr, prop Property, s *Scope) bool {
	for _, a := range args {
		if c.askWith(a, prop, s) != True {
			return false
		}
	}
	return len(args) > 0
}

func (c *Context) askSum(args []Expr, prop Property, s *Scope) TriState {
	switch prop {
	case PropFinite, PropComplex, PropReal, PropRational, PropInteger:
		if c.allTrue(args, prop, s) {
			return True
		}
		return Unknown
	case PropPositive:
		if c.allTrue(args, PropPositive, s) {
			return True
		}
		if c.allTrue(args, PropNegative, s) {
			return False
		}
		return Unknown
	case PropNegative:
		if c.allTrue(args, PropNegative, s) {
			return True
		}
		if c.allTrue(args, PropPositive, s) {
			return False
		}
		return Unknown
	case PropNonzero:
		if c.allTrue(args, PropPositive, s) || c.allTrue(args, PropNegative, s) {
			return True
		}
		return Unknown
	case PropZero:
		if c.allTrue(args, PropPositive, s) || c.allTrue(args, PropNegative, s) {
			return False
		}
		return Unknown
	case PropEven, PropOdd:
		oddCount := 0
		for _, a := range args {
			if c.askWith(a, PropEven, s) == True {
				continue
			}
			if c.askWith(a, PropOdd, s) == True {
				oddCount++
				continue
			}
			return Unknown
		}
		isEven := oddCount%2 == 0
		if prop == PropEven {
			if isEven {
				return True
			}
			return False
		}
		if !isEven {
			return True
		}
		return False
	default:
		return Unknown
	}
}

func (c *Context) askProduct(args []Expr, prop Property, s *Scope) TriState {
	switch prop {
	case PropFinite, PropComplex, PropReal, PropRational, PropInteger:
		if c.allTrue(args, prop, s) {
			return True
		}
		return Unknown
	case PropZero:
		if c.allTrue(args, PropFinite, s) {
			for _, a := range args {
				if c.askWith(a, PropZero, s) == True {
					return True
				}
			}
			if c.allTrue(args, PropNonzero, s) {
				return False
			}
		}
		return Unknown
	case PropNonzero:
		if c.allTrue(args, PropFinite, s) {
			if c.allTrue(args, PropNonzero, s) {
				return True
			}
			for _, a := range args {
				if c.askWith(a, PropZero, s) == True {
					return False
				}
			}
		}
		return Unknown
	case PropPositive, PropNegative:
		sign := 1
		for _, a := range args {
			if c.askWith(a, PropPositive, s) == True {
				continue
			}
			if c.askWith(a, PropNegative, s) == True {
				sign = -sign
				continue
			}
			return Unknown
		}
		if prop == PropPositive {
			if sign > 0 {
				return True
			}
			return False
		}
		if sign < 0 {
			return True
		}
		return False
	case PropEven, PropOdd:
		if !c.allTrue(args, PropInteger, s) {
			return Unknown
		}
		allOdd := true
		for _, a := range args {
			if c.askWith(a, PropEven, s) == True {
				if prop == PropEven {
					return True
				}
				return False
			}
			if c.askWith(a, PropOdd, s) != True {
				allOdd = false
			}
		}
		if allOdd {
			if prop == PropOdd {
				return True
			}
			return False
		}
		return Unknown
	default:
		return Unknown
	}
}

func (c *Context) askPower(base, exp Expr, prop Property, s *Scope) TriState {
	basePos := c.askWith(base, PropPositive, s)
	baseNeg := c.askWith(base, PropNegative, s)
	baseReal := c.askWith(base, PropReal, s)
	baseNonzero := c.askWith(base, PropNonzero, s)
	baseInt := c.askWith(base, PropInteger, s)
	baseRat := c.askWith(base, PropRational, s)
	expReal := c.askWith(exp, PropReal, s)
	expInt := c.askWith(exp, PropInteger, s)

	// Positive base raised to any real exponent is positive (principal real branch).
	if basePos == True && expReal == True {
		switch prop {
		case PropFinite, PropComplex, PropReal, PropNonzero, PropPositive:
			return True
		case PropZero, PropNegative:
			return False
		}
	}

	// Nonzero base raised to integer exponent.
	if baseNonzero == True && expInt == True {
		switch prop {
		case PropNonzero:
			return True
		case PropZero:
			return False
		case PropFinite, PropComplex:
			if c.askWith(base, PropComplex, s) == True {
				return True
			}
		case PropReal:
			if baseReal == True {
				return True
			}
		case PropRational:
			if baseRat == True {
				return True
			}
		}
	}

	// Integer exponent parity and sign rules over reals.
	if exp.IsInteger() {
		ev := exp.n.intVal
		evenExp := ev.Bit(0) == 0
		if baseInt == True && ev.Sign() >= 0 {
			switch prop {
			case PropInteger, PropRational, PropReal, PropComplex, PropFinite:
				return True
			case PropEven, PropOdd:
				if ev.Sign() > 0 {
					return c.askWith(base, prop, s)
				}
			}
		}
		if baseReal == True && (ev.Sign() > 0 || baseNonzero == True) {
			if evenExp {
				switch prop {
				case PropReal, PropComplex, PropFinite:
					return True
				case PropNegative:
					return False
				case PropPositive:
					if baseNonzero == True {
						return True
					}
				}
			} else {
				// Odd integer exponent preserves sign of real base.
				switch prop {
				case PropReal, PropComplex, PropFinite:
					return True
				case PropPositive:
					if basePos == True {
						return True
					}
					if baseNeg == True {
						return False
					}
				case PropNegative:
					if baseNeg == True {
						return True
					}
					if basePos == True {
						return False
					}
				}
			}
		}
	}

	// Negative real base raised to 1/2 is purely imaginary (not real).
	if baseNeg == True && exp.Kind() == Number && !exp.IsInteger() && exp.n.rat.Cmp(big.NewRat(1, 2)) == 0 {
		switch prop {
		case PropFinite, PropComplex, PropNonzero:
			return True
		case PropReal, PropRational, PropInteger, PropPositive, PropNegative, PropZero, PropEven, PropOdd:
			return False
		}
	}

	return Unknown
}

func (c *Context) askFunction(name string, args []Expr, prop Property, s *Scope) TriState {
	if len(args) != 1 {
		return Unknown
	}
	u := args[0]
	uReal := c.askWith(u, PropReal, s)
	uComplex := c.askWith(u, PropComplex, s)
	switch name {
	case "exp":
		if uReal == True {
			switch prop {
			case PropFinite, PropComplex, PropReal, PropNonzero, PropPositive:
				return True
			case PropZero, PropNegative:
				return False
			}
		}
		if uComplex == True {
			switch prop {
			case PropFinite, PropComplex, PropNonzero:
				return True
			case PropZero:
				return False
			}
		}
	case "abs":
		if uComplex == True {
			switch prop {
			case PropFinite, PropComplex, PropReal:
				return True
			case PropNegative:
				return False
			case PropPositive:
				if c.askWith(u, PropNonzero, s) == True {
					return True
				}
				if c.askWith(u, PropZero, s) == True {
					return False
				}
			case PropZero:
				return c.askWith(u, PropZero, s)
			case PropNonzero:
				return c.askWith(u, PropNonzero, s)
			case PropInteger, PropEven, PropOdd:
				if c.askWith(u, PropInteger, s) == True {
					return c.askWith(u, prop, s)
				}
			}
		}
	case "sin", "cos":
		if uReal == True {
			if prop == PropReal || prop == PropComplex || prop == PropFinite {
				return True
			}
		} else if uComplex == True {
			if prop == PropComplex || prop == PropFinite {
				return True
			}
		}
	case "cosh":
		if uReal == True {
			switch prop {
			case PropFinite, PropComplex, PropReal, PropNonzero, PropPositive:
				return True
			case PropZero, PropNegative:
				return False
			}
		}
	case "sinh":
		if uReal == True {
			switch prop {
			case PropFinite, PropComplex, PropReal:
				return True
			case PropPositive, PropNegative, PropZero, PropNonzero:
				return c.askWith(u, prop, s)
			}
		}
	case "log":
		if c.askWith(u, PropPositive, s) == True {
			if prop == PropReal || prop == PropComplex || prop == PropFinite {
				return True
			}
		} else if uComplex == True && c.askWith(u, PropNonzero, s) == True {
			if prop == PropComplex || prop == PropFinite {
				return True
			}
		}
	}
	return Unknown
}
