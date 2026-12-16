package gosym

import (
	"math/big"
)

// Collect groups additive terms in e by powers of x (x^0, x^1, x^k, ...),
// factoring out matching powers of x.
func (c *Context) Collect(e, x Expr) Expr {
	c.check(e, x)
	if x.Kind() != Symbol {
		panic(newError(ErrorMalformed, "collect", "variable must be a symbol"))
	}
	if e.Kind() != Sum {
		return e
	}
	groups := map[Expr][]Expr{}
	var powOrder []Expr
	addTerm := func(pow, coeff Expr) {
		if _, ok := groups[pow]; !ok {
			powOrder = append(powOrder, pow)
		}
		groups[pow] = append(groups[pow], coeff)
	}

	one := c.Int(1)
	for _, term := range e.n.args {
		pow, coeff := splitPowerOf(c, term, x)
		if pow.Equal(one) {
			addTerm(one, coeff)
		} else {
			addTerm(pow, coeff)
		}
	}

	out := make([]Expr, 0, len(powOrder))
	for _, pow := range powOrder {
		coeffSum := c.Add(groups[pow]...)
		if isNum(coeffSum, 0) {
			continue
		}
		if pow.Equal(one) {
			out = append(out, coeffSum)
		} else {
			out = append(out, c.Mul(coeffSum, pow))
		}
	}
	return c.Add(out...)
}

func splitPowerOf(c *Context, term, x Expr) (pow, coeff Expr) {
	if term.Equal(x) {
		return x, c.Int(1)
	}
	if term.Kind() == Power && term.n.args[0].Equal(x) {
		return term, c.Int(1)
	}
	if term.Kind() != Product {
		return c.Int(1), term
	}
	var xFactors []Expr
	var other []Expr
	for _, f := range term.n.args {
		if f.Equal(x) || (f.Kind() == Power && f.n.args[0].Equal(x)) {
			xFactors = append(xFactors, f)
		} else {
			other = append(other, f)
		}
	}
	if len(xFactors) == 0 {
		return c.Int(1), term
	}
	return c.Mul(xFactors...), c.Mul(other...)
}

// splitFraction splits e into (num, den) where e == num / den and den collects
// rational denominators and negative integer powers.
func splitFraction(c *Context, e Expr) (num, den Expr) {
	switch e.Kind() {
	case Number:
		if e.IsInteger() {
			return e, c.Int(1)
		}
		return c.BigInt(e.n.rat.Num()), c.BigInt(e.n.rat.Denom())
	case Power:
		if e.n.args[1].IsInteger() && e.n.args[1].n.intVal.Sign() < 0 {
			posExp := new(big.Int).Neg(e.n.args[1].n.intVal)
			return c.Int(1), c.Pow(e.n.args[0], c.BigInt(posExp))
		}
		return e, c.Int(1)
	case Product:
		var nums, dens []Expr
		for _, f := range e.n.args {
			n, d := splitFraction(c, f)
			if !isNum(n, 1) {
				nums = append(nums, n)
			}
			if !isNum(d, 1) {
				dens = append(dens, d)
			}
		}
		if len(nums) == 0 {
			num = c.Int(1)
		} else {
			num = c.Mul(nums...)
		}
		if len(dens) == 0 {
			den = c.Int(1)
		} else {
			den = c.Mul(dens...)
		}
		return num, den
	default:
		return e, c.Int(1)
	}
}

func factorPowers(c *Context, e Expr) map[Expr]*big.Int {
	out := map[Expr]*big.Int{}
	add := func(base Expr, exp *big.Int) {
		if isNum(base, 1) {
			return
		}
		if out[base] == nil {
			out[base] = new(big.Int)
		}
		out[base].Add(out[base], exp)
	}
	if e.Kind() == Product {
		for _, f := range e.n.args {
			if f.Kind() == Power && f.n.args[1].IsInteger() && f.n.args[1].n.intVal.Sign() > 0 {
				add(f.n.args[0], f.n.args[1].n.intVal)
			} else {
				add(f, bigOne)
			}
		}
	} else if e.Kind() == Power && e.n.args[1].IsInteger() && e.n.args[1].n.intVal.Sign() > 0 {
		add(e.n.args[0], e.n.args[1].n.intVal)
	} else {
		add(e, bigOne)
	}
	return out
}

// CombineFractions combines additive terms over a common denominator while
// preserving original denominator singularities.
func (c *Context) CombineFractions(e Expr, mode RewriteMode) ConditionalResult {
	c.check(e)
	return c.combineFractionsWith(e, mode, nil)
}

// CombineFractions combines additive terms over a common denominator under s.
func (s *Scope) CombineFractions(e Expr, mode RewriteMode) ConditionalResult {
	s.c.check(e)
	return s.c.combineFractionsWith(e, mode, s)
}

func (c *Context) combineFractionsWith(e Expr, mode RewriteMode, s *Scope) ConditionalResult {
	if e.Kind() != Sum {
		return ConditionalResult{Expr: e}
	}
	type frac struct {
		num, den Expr
		factors  map[Expr]*big.Int
	}
	fracs := make([]frac, len(e.n.args))
	lcmFactors := map[Expr]*big.Int{}
	hasDen := false

	for i, term := range e.n.args {
		n, d := splitFraction(c, term)
		if !isNum(d, 1) {
			hasDen = true
		}
		fps := factorPowers(c, d)
		fracs[i] = frac{num: n, den: d, factors: fps}
		for base, exp := range fps {
			if cur, ok := lcmFactors[base]; !ok || exp.Cmp(cur) > 0 {
				lcmFactors[base] = new(big.Int).Set(exp)
			}
		}
	}
	if !hasDen {
		return ConditionalResult{Expr: e}
	}

	var commonFactors []Expr
	for base, exp := range lcmFactors {
		commonFactors = append(commonFactors, c.Pow(base, c.BigInt(exp)))
	}
	commonDen := c.Mul(commonFactors...)

	numTerms := make([]Expr, len(fracs))
	for i, fr := range fracs {
		var scale []Expr
		for base, maxExp := range lcmFactors {
			curExp := fr.factors[base]
			diff := new(big.Int).Set(maxExp)
			if curExp != nil {
				diff.Sub(diff, curExp)
			}
			if diff.Sign() > 0 {
				scale = append(scale, c.Pow(base, c.BigInt(diff)))
			}
		}
		if len(scale) == 0 {
			numTerms[i] = fr.num
		} else {
			numTerms[i] = c.Mul(append([]Expr{fr.num}, scale...)...)
		}
	}
	numSum := c.Add(numTerms...)
	return ConditionalResult{Expr: c.Div(numSum, commonDen)}
}

// Cancel cancels common symbolic and univariate polynomial factors between
// numerator and denominator, respecting assumptions and RewriteMode.
func (c *Context) Cancel(e Expr, mode RewriteMode) ConditionalResult {
	c.check(e)
	return c.cancelWith(e, mode, nil)
}

// Cancel cancels common factors under s's scoped assumptions.
func (s *Scope) Cancel(e Expr, mode RewriteMode) ConditionalResult {
	s.c.check(e)
	return s.c.cancelWith(e, mode, s)
}

func (c *Context) cancelWith(e Expr, mode RewriteMode, s *Scope) ConditionalResult {
	res := c.simplifyWith(e, mode, s)
	if res.Expr.Kind() == Undefined {
		return res
	}
	num, den := splitFraction(c, res.Expr)
	if isNum(den, 1) {
		return res
	}
	// Check if num and den are univariate polynomials in one common symbol.
	freeNum := c.FreeSymbols(num)
	freeDen := c.FreeSymbols(den)
	symSet := map[Expr]bool{}
	for _, sym := range freeNum {
		symSet[sym] = true
	}
	for _, sym := range freeDen {
		symSet[sym] = true
	}
	if len(symSet) != 1 {
		return res
	}
	var x Expr
	for sym := range symSet {
		x = sym
	}
	pNum, err1 := c.AsPolynomial(num, x)
	pDen, err2 := c.AsPolynomial(den, x)
	if err1 != nil || err2 != nil {
		return res
	}
	if pDen.Degree() < 0 {
		return ConditionalResult{Expr: c.Undefined()}
	}
	g := pNum.GCD(pDen)
	if g.Degree() < 1 {
		return res
	}
	qNum, _, err1 := pNum.DivRem(g)
	qDen, _, err2 := pDen.DivRem(g)
	if err1 != nil || err2 != nil {
		return res
	}
	gExpr := g.Expr(c, x)
	conds := append([]Condition(nil), res.Conditions...)
	if c.askWith(gExpr, PropNonzero, s) != True && mode == ModeStrict {
		cond := Condition{Kind: CondNonzero, Expr: gExpr}
		found := false
		for _, existing := range conds {
			if existing == cond {
				found = true
				break
			}
		}
		if !found {
			conds = append(conds, cond)
			sortConditions(conds)
		}
	}
	out := c.Div(qNum.Expr(c, x), qDen.Expr(c, x))
	return ConditionalResult{Expr: out, Conditions: conds}
}

func isSqrtExpr(e Expr) (Expr, bool) {
	if e.Kind() == Power && e.n.args[1].Kind() == Number && !e.n.args[1].IsInteger() {
		if e.n.args[1].n.rat.Cmp(big.NewRat(1, 2)) == 0 {
			return e.n.args[0], true
		}
	}
	return Expr{}, false
}

func hasFractionalPower(e Expr) bool {
	if e.Kind() == Power && e.n.args[1].Kind() == Number && !e.n.args[1].IsInteger() {
		return true
	}
	for _, a := range e.n.args {
		if hasFractionalPower(a) {
			return true
		}
	}
	return false
}

// RationalizeDenominator eliminates square-root radicals from monomial
// denominators (a / sqrt(b)) and two-term conjugate denominators
// (a / (u + v*sqrt(b)) or a / (sqrt(b) + sqrt(d))). Unsupported radical
// denominators return ErrUnsupported rather than claiming success.
func (c *Context) RationalizeDenominator(e Expr) (Expr, error) {
	c.check(e)
	if e.Kind() == Undefined {
		return e, nil
	}
	// Handle direct negative half-power: a * b^(-1/2) -> a * sqrt(b) / b
	if e.Kind() == Power && e.n.args[1].Kind() == Number && !e.n.args[1].IsInteger() {
		if e.n.args[1].n.rat.Cmp(big.NewRat(-1, 2)) == 0 {
			b := e.n.args[0]
			return c.Div(c.Call("sqrt", b), b), nil
		}
		return Expr{}, errorf(ErrorUnsupported, "rationalize denominator", "unsupported fractional power denominator: %s", e)
	}
	if e.Kind() == Product {
		var nums, radBases []Expr
		for _, f := range e.n.args {
			if f.Kind() == Power && f.n.args[1].Kind() == Number && !f.n.args[1].IsInteger() && f.n.args[1].n.rat.Sign() < 0 {
				if f.n.args[1].n.rat.Cmp(big.NewRat(-1, 2)) == 0 {
					radBases = append(radBases, f.n.args[0])
					continue
				}
				return Expr{}, errorf(ErrorUnsupported, "rationalize denominator", "unsupported fractional power denominator: %s", f)
			}
			nums = append(nums, f)
		}
		if len(radBases) > 0 {
			numExpr := c.Int(1)
			if len(nums) > 0 {
				numExpr = c.Mul(nums...)
			}
			var mulNum, mulDen []Expr
			for _, b := range radBases {
				mulNum = append(mulNum, c.Call("sqrt", b))
				mulDen = append(mulDen, b)
			}
			return c.Div(c.Mul(append([]Expr{numExpr}, mulNum...)...), c.Mul(mulDen...)), nil
		}
	}

	num, den := splitFraction(c, e)
	if !hasFractionalPower(den) {
		return e, nil
	}

	// Case 1: single square root in denominator: k * sqrt(b).
	if base, ok := isSqrtExpr(den); ok {
		return c.Div(c.Mul(num, den), base), nil
	}
	if den.Kind() == Product {
		var radBases, rest []Expr
		for _, f := range den.n.args {
			if b, ok := isSqrtExpr(f); ok {
				radBases = append(radBases, b)
			} else if hasFractionalPower(f) {
				return Expr{}, errorf(ErrorUnsupported, "rationalize denominator", "unsupported radical factor: %s", f)
			} else {
				rest = append(rest, f)
			}
		}
		if len(radBases) > 0 {
			var mulNum, mulDen []Expr
			mulDen = append(mulDen, rest...)
			for _, b := range radBases {
				mulNum = append(mulNum, c.Call("sqrt", b))
				mulDen = append(mulDen, b)
			}
			return c.Div(c.Mul(append([]Expr{num}, mulNum...)...), c.Mul(mulDen...)), nil
		}
	}

	// Case 2: two-term sum denominator A + B where A^2 and B^2 are radical-free.
	if den.Kind() == Sum && len(den.n.args) == 2 {
		a, b := den.n.args[0], den.n.args[1]
		aSq, okA := squareEliminatingSqrt(c, a)
		bSq, okB := squareEliminatingSqrt(c, b)
		if okA && okB {
			newDen := c.Sub(aSq, bSq)
			if isNum(newDen, 0) {
				return c.Undefined(), nil
			}
			conj := c.Sub(a, b)
			return c.Div(c.Mul(num, conj), newDen), nil
		}
	}

	return Expr{}, errorf(ErrorUnsupported, "rationalize denominator", "unsupported radical denominator: %s", den)
}

func squareEliminatingSqrt(c *Context, e Expr) (Expr, bool) {
	if !hasFractionalPower(e) {
		return c.Pow(e, c.Int(2)), true
	}
	if base, ok := isSqrtExpr(e); ok {
		return base, true
	}
	if e.Kind() == Product {
		var out []Expr
		for _, f := range e.n.args {
			if base, ok := isSqrtExpr(f); ok {
				out = append(out, base)
			} else if !hasFractionalPower(f) {
				out = append(out, c.Pow(f, c.Int(2)))
			} else {
				return Expr{}, false
			}
		}
		return c.Mul(out...), true
	}
	return Expr{}, false
}

// PowerRules returns domain-safe power identity rules.
func PowerRules() []Rule {
	return []Rule{
		{
			Name:     "power_of_power",
			Priority: 20,
			Pattern:  PatPow(PatPow(Wild("a"), Wild("b")), Wild("c")),
			Precondition: func(c *Context, s *Scope, m Match) bool {
				a, b, exp := m.Bindings["a"], m.Bindings["b"], m.Bindings["c"]
				if c.askWith(a, PropPositive, s) == True &&
					c.askWith(b, PropReal, s) == True &&
					c.askWith(exp, PropReal, s) == True {
					return true
				}
				if c.askWith(exp, PropInteger, s) == True && c.askWith(a, PropFinite, s) == True {
					if n, ok := exp.Int64(); ok && n >= 0 {
						return true
					}
					if c.askWith(a, PropNonzero, s) == True {
						return true
					}
				}
				return false
			},
			Apply: func(c *Context, s *Scope, m Match, mode RewriteMode) (Expr, []Condition, bool) {
				return c.Pow(m.Bindings["a"], c.Mul(m.Bindings["b"], m.Bindings["c"])), nil, true
			},
		},
		{
			Name:     "mul_same_base_powers",
			Priority: 15,
			Pattern:  PatMul(PatPow(Wild("a"), Wild("b")), PatPow(Wild("a"), Wild("c")), WildSeq("rest", 0)),
			Precondition: func(c *Context, s *Scope, m Match) bool {
				a, b, exp := m.Bindings["a"], m.Bindings["b"], m.Bindings["c"]
				if c.askWith(a, PropNonzero, s) == True {
					return true
				}
				return c.askWith(b, PropPositive, s) == True && c.askWith(exp, PropPositive, s) == True
			},
			Apply: func(c *Context, s *Scope, m Match, mode RewriteMode) (Expr, []Condition, bool) {
				merged := c.Pow(m.Bindings["a"], c.Add(m.Bindings["b"], m.Bindings["c"]))
				args := append([]Expr{merged}, m.SeqBindings["rest"]...)
				return c.Mul(args...), nil, true
			},
		},
	}
}

// LogRules returns domain-safe logarithm identity rules requiring positive real arguments.
func LogRules() []Rule {
	return []Rule{
		{
			Name:     "log_power",
			Priority: 20,
			Pattern:  PatCall("log", PatPow(Wild("a"), Wild("n"))),
			Precondition: func(c *Context, s *Scope, m Match) bool {
				return c.askWith(m.Bindings["a"], PropPositive, s) == True &&
					c.askWith(m.Bindings["n"], PropReal, s) == True
			},
			Apply: func(c *Context, s *Scope, m Match, mode RewriteMode) (Expr, []Condition, bool) {
				return c.Mul(m.Bindings["n"], c.Call("log", m.Bindings["a"])), nil, true
			},
		},
		{
			Name:     "log_sum_to_product",
			Priority: 10,
			Pattern:  PatAdd(PatCall("log", Wild("a")), PatCall("log", Wild("b")), WildSeq("rest", 0)),
			Precondition: func(c *Context, s *Scope, m Match) bool {
				return c.askWith(m.Bindings["a"], PropPositive, s) == True &&
					c.askWith(m.Bindings["b"], PropPositive, s) == True
			},
			Apply: func(c *Context, s *Scope, m Match, mode RewriteMode) (Expr, []Condition, bool) {
				merged := c.Call("log", c.Mul(m.Bindings["a"], m.Bindings["b"]))
				args := append([]Expr{merged}, m.SeqBindings["rest"]...)
				return c.Add(args...), nil, true
			},
		},
	}
}

func isNegativeExpr(c *Context, e Expr) (Expr, bool) {
	if e.Kind() == Number && e.n.numSign() < 0 {
		return c.Neg(e), true
	}
	if e.Kind() == Product && e.n.args[0].Kind() == Number && e.n.args[0].n.numSign() < 0 {
		return c.Neg(e), true
	}
	return Expr{}, false
}

// TrigRules returns trigonometric identity rules (Pythagorean, parity, quotient).
func TrigRules() []Rule {
	return []Rule{
		{
			Name:     "pythagorean_sin_cos",
			Priority: 30,
			Pattern: PatAdd(
				PatPow(PatCall("sin", Wild("u")), Wild("two", func(c *Context, e Expr) bool { return isNum(e, 2) })),
				PatPow(PatCall("cos", Wild("u")), Wild("two2", func(c *Context, e Expr) bool { return isNum(e, 2) })),
				WildSeq("rest", 0),
			),
			Apply: func(c *Context, s *Scope, m Match, mode RewriteMode) (Expr, []Condition, bool) {
				args := append([]Expr{c.Int(1)}, m.SeqBindings["rest"]...)
				return c.Add(args...), nil, true
			},
		},
		{
			Name:     "sin_neg",
			Priority: 20,
			Pattern:  PatCall("sin", Wild("u")),
			Precondition: func(c *Context, s *Scope, m Match) bool {
				_, ok := isNegativeExpr(c, m.Bindings["u"])
				return ok
			},
			Apply: func(c *Context, s *Scope, m Match, mode RewriteMode) (Expr, []Condition, bool) {
				pos, _ := isNegativeExpr(c, m.Bindings["u"])
				return c.Neg(c.Call("sin", pos)), nil, true
			},
		},
		{
			Name:     "cos_neg",
			Priority: 20,
			Pattern:  PatCall("cos", Wild("u")),
			Precondition: func(c *Context, s *Scope, m Match) bool {
				_, ok := isNegativeExpr(c, m.Bindings["u"])
				return ok
			},
			Apply: func(c *Context, s *Scope, m Match, mode RewriteMode) (Expr, []Condition, bool) {
				pos, _ := isNegativeExpr(c, m.Bindings["u"])
				return c.Call("cos", pos), nil, true
			},
		},
		{
			Name:     "tan_neg",
			Priority: 20,
			Pattern:  PatCall("tan", Wild("u")),
			Precondition: func(c *Context, s *Scope, m Match) bool {
				_, ok := isNegativeExpr(c, m.Bindings["u"])
				return ok
			},
			Apply: func(c *Context, s *Scope, m Match, mode RewriteMode) (Expr, []Condition, bool) {
				pos, _ := isNegativeExpr(c, m.Bindings["u"])
				return c.Neg(c.Call("tan", pos)), nil, true
			},
		},
		{
			Name:     "sin_over_cos",
			Priority: 15,
			Pattern: PatMul(
				PatCall("sin", Wild("u")),
				PatPow(PatCall("cos", Wild("u")), Wild("neg1", func(c *Context, e Expr) bool { return isNum(e, -1) })),
				WildSeq("rest", 0),
			),
			Apply: func(c *Context, s *Scope, m Match, mode RewriteMode) (Expr, []Condition, bool) {
				args := append([]Expr{c.Call("tan", m.Bindings["u"])}, m.SeqBindings["rest"]...)
				return c.Mul(args...), nil, true
			},
		},
	}
}

// IdentityRules returns a RuleRegistry populated with PowerRules, LogRules, and TrigRules.
func IdentityRules() *RuleRegistry {
	reg := NewRuleRegistry()
	reg.Register(PowerRules()...)
	reg.Register(LogRules()...)
	reg.Register(TrigRules()...)
	return reg
}
