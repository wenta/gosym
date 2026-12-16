package gosym

import (
	"math/big"
	"sort"
)

// RewriteMode controls how domain-sensitive identities are applied.
type RewriteMode uint8

const (
	// ModeStrict preserves exact mathematical domains: cancellation of poles
	// (such as x/x -> 1) and branch-sensitive rewrites require either proven
	// assumptions or explicit side conditions in ConditionalResult.
	ModeStrict RewriteMode = iota
	// ModeFormal applies formal algebraic cancellations (such as x/x -> 1 when
	// x is not known to be zero) without emitting side conditions, while still
	// preserving undefined results and branch cuts for complex radicals/logs.
	ModeFormal
)

func (m RewriteMode) String() string {
	switch m {
	case ModeStrict:
		return "strict"
	case ModeFormal:
		return "formal"
	default:
		return "unknown"
	}
}

// ConditionKind classifies a mathematical side condition attached to a rewrite.
type ConditionKind uint8

const (
	CondNonzero ConditionKind = iota + 1
	CondPositive
	CondNonnegative
	CondReal
	CondDefined
)

func (k ConditionKind) String() string {
	switch k {
	case CondNonzero:
		return "nonzero"
	case CondPositive:
		return "positive"
	case CondNonnegative:
		return "nonnegative"
	case CondReal:
		return "real"
	case CondDefined:
		return "defined"
	default:
		return "unknown"
	}
}

// Condition states a domain constraint required for a ConditionalResult to hold.
type Condition struct {
	Kind ConditionKind
	Expr Expr
}

func (cond Condition) String() string {
	switch cond.Kind {
	case CondNonzero:
		return cond.Expr.String() + " != 0"
	case CondPositive:
		return cond.Expr.String() + " > 0"
	case CondNonnegative:
		return cond.Expr.String() + " >= 0"
	case CondReal:
		return cond.Expr.String() + " in R"
	case CondDefined:
		return "defined(" + cond.Expr.String() + ")"
	default:
		return cond.Kind.String()
	}
}

// ConditionalResult pairs a rewritten expression with any side conditions
// needed for the rewrite to be valid on the expression's domain.
type ConditionalResult struct {
	Expr       Expr
	Conditions []Condition
}

// Unconditional reports whether the result holds without extra side conditions.
func (r ConditionalResult) Unconditional() bool {
	return len(r.Conditions) == 0
}

// Simplify rewrites e under c's assumptions according to mode, returning any
// required domain side conditions in ConditionalResult.
func (c *Context) Simplify(e Expr, mode RewriteMode) ConditionalResult {
	c.check(e)
	return c.simplifyWith(e, mode, nil)
}

// Simplify rewrites e under s's scoped assumptions according to mode.
func (s *Scope) Simplify(e Expr, mode RewriteMode) ConditionalResult {
	s.c.check(e)
	return s.c.simplifyWith(e, mode, s)
}

func (c *Context) simplifyWith(e Expr, mode RewriteMode, s *Scope) ConditionalResult {
	condSeen := map[Condition]bool{}
	var conds []Condition
	addCond := func(kind ConditionKind, expr Expr) {
		cond := Condition{Kind: kind, Expr: expr}
		if !condSeen[cond] {
			condSeen[cond] = true
			conds = append(conds, cond)
		}
	}

	var rewrite func(Expr) Expr
	rewrite = func(a Expr) Expr {
		if a.Kind() == Undefined || a.Kind() == Number || a.Kind() == Symbol || a.Kind() == Constant {
			return a
		}
		args := a.Args()
		for i, ch := range args {
			args[i] = rewrite(ch)
		}
		cur := c.rebuild(a, args)
		if cur.Kind() == Undefined {
			return cur
		}
		switch cur.Kind() {
		case Product:
			return c.simplifyProduct(cur, mode, s, addCond)
		case Power:
			return c.simplifyPower(cur, mode, s, addCond)
		case Function:
			return c.simplifyFunction(cur, mode, s, addCond)
		default:
			return cur
		}
	}

	out := rewrite(e)
	if out.Kind() == Undefined {
		return ConditionalResult{Expr: out}
	}
	sort.Slice(conds, func(i, j int) bool {
		if conds[i].Kind != conds[j].Kind {
			return conds[i].Kind < conds[j].Kind
		}
		return structuralLess(conds[i].Expr, conds[j].Expr)
	})
	return ConditionalResult{Expr: out, Conditions: conds}
}

func (c *Context) simplifyProduct(p Expr, mode RewriteMode, s *Scope, addCond func(ConditionKind, Expr)) Expr {
	type baseGroup struct {
		exp      *big.Int
		hasNeg   bool
		count    int
		original []Expr
	}
	var numeric []Expr
	var other []Expr
	groups := map[Expr]*baseGroup{}
	var baseOrder []Expr

	for _, f := range p.n.args {
		if f.Kind() == Number {
			numeric = append(numeric, f)
			continue
		}
		base := f
		exp := big.NewInt(1)
		if f.Kind() == Power && f.n.args[1].IsInteger() {
			base = f.n.args[0]
			exp = new(big.Int).Set(f.n.args[1].n.intVal)
		}
		if isInfinity(base) {
			other = append(other, f)
			continue
		}
		g, ok := groups[base]
		if !ok {
			g = &baseGroup{exp: new(big.Int)}
			groups[base] = g
			baseOrder = append(baseOrder, base)
		}
		g.exp.Add(g.exp, exp)
		if exp.Sign() < 0 {
			g.hasNeg = true
		}
		g.count++
		g.original = append(g.original, f)
	}

	out := make([]Expr, 0, len(p.n.args))
	out = append(out, numeric...)
	out = append(out, other...)

	for _, base := range baseOrder {
		g := groups[base]
		if g.hasNeg && c.askWith(base, PropZero, s) == True {
			return c.Undefined()
		}
		if g.count == 1 || !g.hasNeg {
			out = append(out, g.original...)
			continue
		}
		// Cancellation across negative exponent(s).
		if g.exp.Sign() >= 0 {
			// Pole at base == 0 is eliminated by cancellation.
			if c.askWith(base, PropNonzero, s) != True {
				if mode == ModeStrict {
					addCond(CondNonzero, base)
				}
			}
		}
		if g.exp.Sign() == 0 {
			out = append(out, c.Int(1))
		} else if g.exp.Cmp(bigOne) == 0 {
			out = append(out, base)
		} else {
			out = append(out, c.Pow(base, c.BigInt(g.exp)))
		}
	}
	return c.Mul(out...)
}

func (c *Context) simplifyPower(p Expr, mode RewriteMode, s *Scope, addCond func(ConditionKind, Expr)) Expr {
	base, exp := p.n.args[0], p.n.args[1]

	// Negative exponent on a known-zero base is undefined.
	if exp.Kind() == Number && exp.n.numSign() < 0 && c.askWith(base, PropZero, s) == True {
		return c.Undefined()
	}

	// sqrt(u^2) = (u^2)^(1/2)
	if exp.Kind() == Number && !exp.IsInteger() && exp.n.rat.Cmp(big.NewRat(1, 2)) == 0 {
		if base.Kind() == Power && isNum(base.n.args[1], 2) {
			u := base.n.args[0]
			if c.askWith(u, PropPositive, s) == True {
				return u
			}
			if c.askWith(u, PropReal, s) == True && c.askWith(u, PropNegative, s) == False {
				return u
			}
			if c.askWith(u, PropNegative, s) == True {
				return c.Neg(u)
			}
			if c.askWith(u, PropReal, s) == True {
				return c.Call("abs", u)
			}
			// Complex u: principal branch sqrt(u^2) is not generally u or abs(u).
			return p
		}
	}

	// (sqrt(u))^2 = (u^(1/2))^2 = u for finite/complex u.
	if isNum(exp, 2) && base.Kind() == Power {
		innerExp := base.n.args[1]
		if innerExp.Kind() == Number && !innerExp.IsInteger() && innerExp.n.rat.Cmp(big.NewRat(1, 2)) == 0 {
			u := base.n.args[0]
			if c.askWith(u, PropFinite, s) == True || mode == ModeFormal {
				return u
			}
			addCond(CondDefined, u)
			return u
		}
	}

	// abs(u)^2 = u^2 when u is real.
	if isNum(exp, 2) && base.Kind() == Function && base.Name() == "abs" && len(base.n.args) == 1 {
		u := base.n.args[0]
		if c.askWith(u, PropReal, s) == True {
			return c.Pow(u, c.Int(2))
		}
	}

	return p
}

func (c *Context) simplifyFunction(f Expr, mode RewriteMode, s *Scope, addCond func(ConditionKind, Expr)) Expr {
	if len(f.n.args) != 1 {
		return f
	}
	u := f.n.args[0]
	switch f.Name() {
	case "abs":
		if c.askWith(u, PropPositive, s) == True {
			return u
		}
		if c.askWith(u, PropReal, s) == True && c.askWith(u, PropNegative, s) == False {
			return u
		}
		if c.askWith(u, PropNegative, s) == True {
			return c.Neg(u)
		}
	case "log":
		if c.askWith(u, PropZero, s) == True {
			return c.Undefined()
		}
		if u.Kind() == Function && u.Name() == "exp" && len(u.n.args) == 1 {
			inner := u.n.args[0]
			if c.askWith(inner, PropReal, s) == True {
				return inner
			}
		}
	case "exp":
		if u.Kind() == Function && u.Name() == "log" && len(u.n.args) == 1 {
			inner := u.n.args[0]
			if c.askWith(inner, PropZero, s) == True {
				return c.Undefined()
			}
			if c.askWith(inner, PropNonzero, s) == True && c.askWith(inner, PropComplex, s) == True {
				return inner
			}
			if mode == ModeStrict {
				addCond(CondNonzero, inner)
			}
			return inner
		}
	}
	return f
}
