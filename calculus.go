package gosym

import (
	"context"
	"math"
	"math/big"
	"sort"
)

// Diff computes the formal derivative on the domain where the expression is
// differentiable. Unsupported function derivatives return an error.
func (c *Context) Diff(e, x Expr) (Expr, error) {
	return c.DiffContext(context.Background(), e, x, Budget{})
}

// DiffContext computes the formal derivative while honoring ctx cancellation
// and per-operation resource budgets.
func (c *Context) DiffContext(ctx context.Context, e, x Expr, budget Budget) (Expr, error) {
	c.check(e, x)
	if x.Kind() != Symbol {
		return Expr{}, newError(ErrorMalformed, "differentiate", "variable must be a symbol")
	}
	bs, err := newBudgetState(ctx, c, "differentiate", budget)
	if err != nil {
		return Expr{}, err
	}
	memo := map[Expr]Expr{}
	var d func(Expr, int) (Expr, error)
	d = func(a Expr, depth int) (Expr, error) {
		if err := bs.checkDepth(depth); err != nil {
			return Expr{}, err
		}
		if r, ok := memo[a]; ok {
			return r, nil
		}
		if err := bs.visitNode(); err != nil {
			return Expr{}, err
		}
		if err := bs.consumeWork(1); err != nil {
			return Expr{}, err
		}
		if err := bs.checkExprBits(a); err != nil {
			return Expr{}, err
		}
		var r Expr
		switch a.Kind() {
		case Undefined:
			return Expr{}, newError(ErrorUndefined, "differentiate", "undefined expression")
		case Number:
			r = c.Int(0)
		case Constant:
			if isInfinity(a) {
				return Expr{}, newError(ErrorUndefined, "differentiate", "cannot differentiate infinity")
			}
			r = c.Int(0)
		case Symbol:
			r = c.Int(0)
			if a.Equal(x) {
				r = c.Int(1)
			}
		case Sum:
			terms := make([]Expr, 0, len(a.n.args))
			for _, v := range a.n.args {
				dv, err := d(v, depth+1)
				if err != nil {
					return Expr{}, err
				}
				terms = append(terms, dv)
			}
			r = c.Add(terms...)
		case Product:
			terms := []Expr{}
			for i, v := range a.n.args {
				dv, err := d(v, depth+1)
				if err != nil {
					return Expr{}, err
				}
				if isNum(dv, 0) {
					continue
				}
				if err := bs.consumeWork(1); err != nil {
					return Expr{}, err
				}
				f := a.Args()
				f[i] = dv
				terms = append(terms, c.Mul(f...))
			}
			r = c.Add(terms...)
		case Power:
			b, p := a.n.args[0], a.n.args[1]
			db, err := d(b, depth+1)
			if err != nil {
				return Expr{}, err
			}
			dp, err := d(p, depth+1)
			if err != nil {
				return Expr{}, err
			}
			if !isNum(dp, 0) {
				return Expr{}, newError(ErrorUnsupported, "differentiate", "variable exponent")
			}
			r = c.Mul(p, c.Pow(b, c.Sub(p, c.Int(1))), db)
		case Function:
			if len(a.n.args) != 1 {
				return Expr{}, errorf(ErrorUnsupported, "differentiate", "function arity for %s", a.Name())
			}
			u := a.n.args[0]
			du, err := d(u, depth+1)
			if err != nil {
				return Expr{}, err
			}
			if isNum(du, 0) {
				r = du
				break
			}
			switch a.Name() {
			case "sin":
				r = c.Call("cos", u)
			case "cos":
				r = c.Neg(c.Call("sin", u))
			case "tan":
				r = c.Pow(c.Call("cos", u), c.Int(-2))
			case "exp":
				r = a
			case "log":
				r = c.Pow(u, c.Int(-1))
			case "sinh":
				r = c.Call("cosh", u)
			case "cosh":
				r = c.Call("sinh", u)
			default:
				return Expr{}, errorf(ErrorUnsupported, "differentiate", "function %s", a.Name())
			}
			r = c.Mul(r, du)
		default:
			return Expr{}, newError(ErrorMalformed, "differentiate", "invalid expression")
		}
		if err := bs.checkExprBits(r); err != nil {
			return Expr{}, err
		}
		if err := bs.checkNodes(); err != nil {
			return Expr{}, err
		}
		memo[a] = r
		return r, nil
	}
	return d(e, 1)
}

// Substitute performs simultaneous, non-recursive replacement of symbols.
func (c *Context) Substitute(e Expr, replacements map[Expr]Expr) Expr {
	c.check(e)
	for k, v := range replacements {
		c.check(k, v)
		if k.Kind() != Symbol {
			panic(newError(ErrorMalformed, "substitute", "replacement key must be a symbol"))
		}
	}
	r, err := c.SubstituteContext(context.Background(), e, replacements, Budget{})
	if err != nil {
		panic(err)
	}
	return r
}

// SubstituteContext performs simultaneous, non-recursive symbol replacement
// while honoring ctx cancellation and per-operation resource budgets.
func (c *Context) SubstituteContext(ctx context.Context, e Expr, replacements map[Expr]Expr, budget Budget) (Expr, error) {
	c.check(e)
	for k, v := range replacements {
		c.check(k, v)
		if k.Kind() != Symbol {
			return Expr{}, newError(ErrorMalformed, "substitute", "replacement key must be a symbol")
		}
	}
	bs, err := newBudgetState(ctx, c, "substitute", budget)
	if err != nil {
		return Expr{}, err
	}
	memo := map[Expr]Expr{}
	var visit func(Expr, int) (Expr, error)
	visit = func(a Expr, depth int) (Expr, error) {
		if err := bs.checkDepth(depth); err != nil {
			return Expr{}, err
		}
		if r, ok := replacements[a]; ok {
			if err := bs.checkExprBits(r); err != nil {
				return Expr{}, err
			}
			return r, nil
		}
		if r, ok := memo[a]; ok {
			return r, nil
		}
		if err := bs.visitNode(); err != nil {
			return Expr{}, err
		}
		if err := bs.consumeWork(1); err != nil {
			return Expr{}, err
		}
		if err := bs.checkExprBits(a); err != nil {
			return Expr{}, err
		}
		if len(a.n.args) == 0 {
			return a, nil
		}
		args := a.Args()
		for i, b := range args {
			v, err := visit(b, depth+1)
			if err != nil {
				return Expr{}, err
			}
			args[i] = v
		}
		r := c.rebuild(a, args)
		if err := bs.checkExprBits(r); err != nil {
			return Expr{}, err
		}
		if err := bs.checkNodes(); err != nil {
			return Expr{}, err
		}
		memo[a] = r
		return r, nil
	}
	return visit(e, 1)
}

func (c *Context) rebuild(a Expr, args []Expr) Expr {
	switch a.Kind() {
	case Sum:
		return c.Add(args...)
	case Product:
		return c.Mul(args...)
	case Power:
		return c.Pow(args[0], args[1])
	case Function:
		return c.Call(a.Name(), args...)
	}
	return a
}

func (c *Context) FreeSymbols(e Expr) []Expr {
	c.check(e)
	seen := map[Expr]bool{}
	var out []Expr
	var walk func(Expr)
	walk = func(a Expr) {
		if seen[a] {
			return
		}
		seen[a] = true
		if a.Kind() == Symbol {
			out = append(out, a)
		}
		for _, b := range a.n.args {
			walk(b)
		}
	}
	walk(e)
	sort.Slice(out, func(i, j int) bool { return out[i].Name() < out[j].Name() })
	return out
}

func (c *Context) EvalExact(e Expr, values map[Expr]Expr) (*big.Rat, error) {
	return c.EvalExactContext(context.Background(), e, values, Budget{})
}

// EvalExactContext substitutes symbol values and requires an exact rational
// result while honoring ctx cancellation and resource budgets.
func (c *Context) EvalExactContext(ctx context.Context, e Expr, values map[Expr]Expr, budget Budget) (*big.Rat, error) {
	r, err := c.SubstituteContext(ctx, e, values, budget)
	if err != nil {
		return nil, err
	}
	if n, ok := r.Rational(); ok {
		return n, nil
	}
	return nil, errorf(ErrorUnsupported, "evaluate exact", "result is not rational: %s", r)
}

// EvalFloat evaluates in the real float64 domain; non-finite results are errors.
func (c *Context) EvalFloat(e Expr, values map[string]float64) (float64, error) {
	return c.EvalFloatContext(context.Background(), e, values, Budget{})
}

// EvalFloatContext evaluates in the real float64 domain while honoring ctx
// cancellation and per-operation resource budgets.
func (c *Context) EvalFloatContext(ctx context.Context, e Expr, values map[string]float64, budget Budget) (float64, error) {
	c.check(e)
	bs, err := newBudgetState(ctx, c, "evaluate float", budget)
	if err != nil {
		return 0, err
	}
	memo := map[Expr]float64{}
	var eval func(Expr, int) (float64, error)
	eval = func(a Expr, depth int) (float64, error) {
		if err := bs.checkDepth(depth); err != nil {
			return 0, err
		}
		if v, ok := memo[a]; ok {
			return v, nil
		}
		if err := bs.visitNode(); err != nil {
			return 0, err
		}
		if err := bs.consumeWork(1); err != nil {
			return 0, err
		}
		if err := bs.checkExprBits(a); err != nil {
			return 0, err
		}
		var v float64
		switch a.Kind() {
		case Number:
			v, _ = a.n.ratView().Float64()
		case Constant:
			switch a.n.name {
			case ConstPi:
				v = math.Pi
			case ConstE:
				v = math.E
			case ConstI:
				return 0, newError(ErrorUnsupported, "evaluate float", "imaginary constant I is not in the real float64 domain")
			default:
				return 0, errorf(ErrorUndefined, "evaluate float", "non-finite constant %s", a.n.name)
			}
		case Symbol:
			var ok bool
			v, ok = values[a.Name()]
			if !ok {
				return 0, errorf(ErrorMalformed, "evaluate float", "missing value for %s", a.Name())
			}
		case Undefined:
			return 0, newError(ErrorUndefined, "evaluate float", "undefined expression")
		default:
			args := make([]float64, len(a.n.args))
			for i, b := range a.n.args {
				n, err := eval(b, depth+1)
				if err != nil {
					return 0, err
				}
				args[i] = n
			}
			switch a.Kind() {
			case Sum:
				for _, n := range args {
					v += n
				}
			case Product:
				v = 1
				for _, n := range args {
					v *= n
				}
			case Power:
				v = math.Pow(args[0], args[1])
			case Function:
				if len(args) != 1 {
					return 0, errorf(ErrorUnsupported, "evaluate float", "function arity for %s", a.Name())
				}
				n := args[0]
				switch a.Name() {
				case "sin":
					v = math.Sin(n)
				case "cos":
					v = math.Cos(n)
				case "tan":
					v = math.Tan(n)
				case "exp":
					v = math.Exp(n)
				case "log":
					v = math.Log(n)
				case "abs":
					v = math.Abs(n)
				case "sinh":
					v = math.Sinh(n)
				case "cosh":
					v = math.Cosh(n)
				default:
					return 0, errorf(ErrorUnsupported, "evaluate float", "function %s", a.Name())
				}
			default:
				return 0, newError(ErrorMalformed, "evaluate float", "invalid expression")
			}
		}
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, errorf(ErrorUndefined, "evaluate float", "non-finite real result for %s", a)
		}
		memo[a] = v
		return v, nil
	}
	return eval(e, 1)
}

// Expand distributes products and nonnegative integer powers over sums.
// budget bounds the number of generated term pairs and expanded powers.
func (c *Context) Expand(e Expr, budget int) (Expr, error) {
	c.check(e)
	if budget <= 0 {
		return Expr{}, newError(ErrorMalformed, "expand", "budget must be positive")
	}
	return c.ExpandContext(context.Background(), e, Budget{MaxWork: budget})
}

// ExpandContext distributes products and nonnegative integer powers over sums
// while honoring ctx cancellation and per-operation resource budgets.
func (c *Context) ExpandContext(ctx context.Context, e Expr, budget Budget) (Expr, error) {
	c.check(e)
	bs, err := newBudgetState(ctx, c, "expand", budget)
	if err != nil {
		return Expr{}, err
	}
	memo := map[Expr]Expr{}
	mul := func(a, b Expr) (Expr, error) {
		as, bsArgs := []Expr{a}, []Expr{b}
		if a.Kind() == Sum {
			as = a.n.args
		}
		if b.Kind() == Sum {
			bsArgs = b.n.args
		}
		if bs.budget.MaxWork > 0 {
			rem := bs.budget.MaxWork - bs.work
			if len(as) > rem/len(bsArgs) {
				return Expr{}, newError(ErrorBudgetExceeded, "expand", "term-pair budget exceeded")
			}
		}
		if err := bs.consumeWork(len(as) * len(bsArgs)); err != nil {
			return Expr{}, err
		}
		terms := make([]Expr, 0, len(as)*len(bsArgs))
		for _, x := range as {
			for _, y := range bsArgs {
				if err := bs.checkContext(); err != nil {
					return Expr{}, err
				}
				t := c.Mul(x, y)
				if err := bs.checkExprBits(t); err != nil {
					return Expr{}, err
				}
				if err := bs.checkNodes(); err != nil {
					return Expr{}, err
				}
				terms = append(terms, t)
			}
		}
		res := c.Add(terms...)
		if err := bs.checkExprBits(res); err != nil {
			return Expr{}, err
		}
		if err := bs.checkNodes(); err != nil {
			return Expr{}, err
		}
		return res, nil
	}
	var expand func(Expr, int) (Expr, error)
	expand = func(a Expr, depth int) (Expr, error) {
		if err := bs.checkDepth(depth); err != nil {
			return Expr{}, err
		}
		if r, ok := memo[a]; ok {
			return r, nil
		}
		if err := bs.visitNode(); err != nil {
			return Expr{}, err
		}
		if err := bs.checkExprBits(a); err != nil {
			return Expr{}, err
		}
		args := a.Args()
		for i, b := range args {
			r, err := expand(b, depth+1)
			if err != nil {
				return Expr{}, err
			}
			args[i] = r
		}
		r := c.rebuild(a, args)
		switch a.Kind() {
		case Product:
			r = c.Int(1)
			for _, b := range args {
				v, err := mul(r, b)
				if err != nil {
					return Expr{}, err
				}
				r = v
			}
		case Power:
			n, ok := integer(args[1])
			if ok && n >= 0 && args[0].Kind() == Sum {
				if bs.budget.MaxWork > 0 && n > int64(bs.budget.MaxWork-bs.work) {
					return Expr{}, newError(ErrorBudgetExceeded, "expand", "power budget exceeded")
				}
				r = c.Int(1)
				for i := int64(0); i < n; i++ {
					v, err := mul(r, args[0])
					if err != nil {
						return Expr{}, err
					}
					r = v
				}
			}
		}
		if err := bs.checkExprBits(r); err != nil {
			return Expr{}, err
		}
		if err := bs.checkNodes(); err != nil {
			return Expr{}, err
		}
		memo[a] = r
		return r, nil
	}
	return expand(e, 1)
}
