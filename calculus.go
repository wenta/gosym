package gosym

import (
	"context"
	"errors"
	"math"
	"math/big"
	"math/cmplx"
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
	return c.diffWithBudgetState(e, x, bs)
}

func (c *Context) diffWithBudgetState(e, x Expr, bs *budgetState) (Expr, error) {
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
			if isNum(dp, 0) {
				r = c.Mul(p, c.Pow(b, c.Sub(p, c.Int(1))), db)
			} else {
				if isNum(b, 0) || c.askWith(b, PropZero, nil) == True {
					return Expr{}, newError(ErrorUndefined, "differentiate", "zero base in variable exponent")
				}
				r = c.Mul(a, c.Add(c.Mul(dp, c.Call("log", b)), c.Mul(p, db, c.Pow(b, c.Int(-1)))))
			}
		case Function:
			if a.Name() == "Derivative" {
				order, err := derivativeOrder(a)
				if err != nil {
					return Expr{}, err
				}
				if a.n.args[1].Equal(x) {
					if order == maxInt() {
						return Expr{}, newError(ErrorBudgetExceeded, "differentiate", "derivative order exceeds platform limit")
					}
					r = c.Derivative(a.n.args[0], x, order+1)
					break
				}
				return Expr{}, errorf(ErrorUnsupported, "differentiate", "mixed partial unevaluated Derivative")
			}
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
			case "tanh":
				r = c.Pow(c.Call("cosh", u), c.Int(-2))
			case "asin":
				r = c.Pow(c.Sub(c.Int(1), c.Pow(u, c.Int(2))), c.Rat(big.NewRat(-1, 2)))
			case "acos":
				r = c.Neg(c.Pow(c.Sub(c.Int(1), c.Pow(u, c.Int(2))), c.Rat(big.NewRat(-1, 2))))
			case "atan":
				r = c.Pow(c.Add(c.Int(1), c.Pow(u, c.Int(2))), c.Int(-1))
			case "asinh":
				r = c.Pow(c.Add(c.Int(1), c.Pow(u, c.Int(2))), c.Rat(big.NewRat(-1, 2)))
			case "acosh":
				r = c.Pow(c.Sub(c.Pow(u, c.Int(2)), c.Int(1)), c.Rat(big.NewRat(-1, 2)))
			case "atanh":
				r = c.Pow(c.Sub(c.Int(1), c.Pow(u, c.Int(2))), c.Int(-1))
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

func maxInt() int {
	return int(^uint(0) >> 1)
}

func derivativeOrder(e Expr) (int, error) {
	if e.Kind() != Function || e.Name() != "Derivative" || (len(e.n.args) != 2 && len(e.n.args) != 3) {
		return 0, newError(ErrorMalformed, "derivative", "expected Derivative(expression, variable[, order])")
	}
	if e.n.args[1].Kind() != Symbol {
		return 0, newError(ErrorMalformed, "derivative", "variable must be a symbol")
	}
	if len(e.n.args) == 2 {
		return 1, nil
	}
	n, ok := e.n.args[2].BigInt()
	if !ok || n.Sign() < 1 || !n.IsInt64() || n.Int64() > int64(maxInt()) {
		return 0, newError(ErrorMalformed, "derivative", "order must be a positive platform-sized integer")
	}
	return int(n.Int64()), nil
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
	var visit func(Expr, map[Expr]Expr, int) (Expr, error)
	visit = func(a Expr, repl map[Expr]Expr, depth int) (Expr, error) {
		if err := bs.checkDepth(depth); err != nil {
			return Expr{}, err
		}
		if r, ok := repl[a]; ok {
			if err := bs.checkExprBits(r); err != nil {
				return Expr{}, err
			}
			return r, nil
		}
		if len(repl) == len(replacements) {
			if r, ok := memo[a]; ok {
				return r, nil
			}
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
		if a.Kind() == Binder {
			param, body := a.n.args[0], a.n.args[1]
			// Shadow bound variable inside body.
			innerRepl := make(map[Expr]Expr, len(repl))
			for k, v := range repl {
				if !k.Equal(param) {
					innerRepl[k] = v
				}
			}
			if len(innerRepl) == 0 {
				return a, nil
			}
			// Check whether param would be captured by any free symbol in an active replacement.
			bodyFree := c.freeSymbolSet(body)
			captured := false
			avoid := map[string]bool{param.Name(): true}
			for s := range bodyFree {
				avoid[s.Name()] = true
			}
			for k, v := range innerRepl {
				if !bodyFree[k] {
					continue
				}
				vFree := c.freeSymbolSet(v)
				for s := range vFree {
					avoid[s.Name()] = true
					if s.Equal(param) {
						captured = true
					}
				}
			}
			newParam := param
			if captured {
				newParam = c.freshSymbol(param.Name(), avoid)
				innerRepl[param] = newParam
			}
			newBody, err := visit(body, innerRepl, depth+1)
			if err != nil {
				return Expr{}, err
			}
			r := c.Bind(a.Name(), newParam, newBody)
			if err := bs.checkNodes(); err != nil {
				return Expr{}, err
			}
			return r, nil
		}
		if len(a.n.args) == 0 {
			return a, nil
		}
		args := a.Args()
		for i, b := range args {
			v, err := visit(b, repl, depth+1)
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
		if len(repl) == len(replacements) {
			memo[a] = r
		}
		return r, nil
	}
	return visit(e, replacements, 1)
}

func (c *Context) freshSymbol(base string, avoid map[string]bool) Expr {
	for i := 1; ; i++ {
		cand := base + "_" + itoa(i)
		if !avoid[cand] && validSymbolName(cand) {
			return c.Symbol(cand)
		}
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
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
	case Binder:
		return c.Bind(a.Name(), args[0], args[1])
	case NonCommProduct:
		return c.NonCommMul(args...)
	}
	return a
}

func (c *Context) freeSymbolSet(e Expr) map[Expr]bool {
	out := map[Expr]bool{}
	var walk func(Expr, map[Expr]int)
	walk = func(a Expr, bound map[Expr]int) {
		switch a.Kind() {
		case Symbol:
			if bound[a] == 0 {
				out[a] = true
			}
		case Binder:
			param := a.n.args[0]
			if bound == nil {
				bound = map[Expr]int{}
			}
			bound[param]++
			walk(a.n.args[1], bound)
			bound[param]--
		default:
			for _, b := range a.n.args {
				walk(b, bound)
			}
		}
	}
	walk(e, nil)
	return out
}

func (c *Context) FreeSymbols(e Expr) []Expr {
	c.check(e)
	set := c.freeSymbolSet(e)
	out := make([]Expr, 0, len(set))
	for s := range set {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name() < out[j].Name() })
	return out
}

// BoundSymbols returns all unique bound symbols introduced by Binder nodes in e,
// sorted lexicographically by name.
func (c *Context) BoundSymbols(e Expr) []Expr {
	c.check(e)
	seen := map[Expr]bool{}
	var out []Expr
	var walk func(Expr)
	walk = func(a Expr) {
		if a.Kind() == Binder {
			param := a.n.args[0]
			if !seen[param] {
				seen[param] = true
				out = append(out, param)
			}
			walk(a.n.args[1])
			return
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
				case "tanh":
					v = math.Tanh(n)
				case "asin":
					v = math.Asin(n)
				case "acos":
					v = math.Acos(n)
				case "atan":
					v = math.Atan(n)
				case "asinh":
					v = math.Asinh(n)
				case "acosh":
					v = math.Acosh(n)
				case "atanh":
					v = math.Atanh(n)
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
	return c.expandWithBudgetState(e, bs, 0)
}

// expandWithBudgetState expands e while charging all work to bs. When
// maxAdditionalWork is positive it also caps this nested expansion relative
// to the work already consumed by its parent operation.
func (c *Context) expandWithBudgetState(e Expr, bs *budgetState, maxAdditionalWork int) (Expr, error) {
	startWork := bs.work
	consumeWork := func(units int) error {
		if maxAdditionalWork > 0 && units > maxAdditionalWork-(bs.work-startWork) {
			return errorf(ErrorBudgetExceeded, bs.op, "nested expansion work budget %d exceeded", maxAdditionalWork)
		}
		return bs.consumeWork(units)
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
				return Expr{}, newError(ErrorBudgetExceeded, bs.op, "term-pair budget exceeded")
			}
		}
		if err := consumeWork(len(as) * len(bsArgs)); err != nil {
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
					return Expr{}, newError(ErrorBudgetExceeded, bs.op, "power budget exceeded")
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

// Derivative constructs an unevaluated symbolic derivative Derivative(e, x)
// (for order == 1) or Derivative(e, x, order) (for order > 1).
func (c *Context) Derivative(e, x Expr, order int) Expr {
	c.check(e, x)
	if x.Kind() != Symbol {
		panic(newError(ErrorMalformed, "derivative", "variable must be a symbol"))
	}
	if order < 1 {
		panic(newError(ErrorMalformed, "derivative", "order must be >= 1"))
	}
	if order == 1 {
		return c.Call("Derivative", e, x)
	}
	return c.Call("Derivative", e, x, c.Int(int64(order)))
}

// DiffN computes the n-th derivative of e with respect to x.
func (c *Context) DiffN(e, x Expr, n int) (Expr, error) {
	return c.DiffNContext(context.Background(), e, x, n, Budget{})
}

// DiffNContext computes the n-th derivative while honoring ctx and budget.
func (c *Context) DiffNContext(ctx context.Context, e, x Expr, n int, budget Budget) (Expr, error) {
	c.check(e, x)
	if x.Kind() != Symbol {
		return Expr{}, newError(ErrorMalformed, "differentiate", "variable must be a symbol")
	}
	if n < 0 {
		return Expr{}, newError(ErrorMalformed, "differentiate", "order must not be negative")
	}
	bs, err := newBudgetState(ctx, c, "differentiate", budget)
	if err != nil {
		return Expr{}, err
	}
	cur := e
	for i := 0; i < n; i++ {
		if err := bs.consumeWork(1); err != nil {
			return Expr{}, err
		}
		cur, err = c.diffWithBudgetState(cur, x, bs)
		if err != nil {
			return Expr{}, err
		}
	}
	return cur, nil
}

// DiffFormal differentiates e with respect to x, representing unsupported
// function derivatives as unevaluated Derivative nodes rather than failing.
func (c *Context) DiffFormal(e, x Expr) (Expr, error) {
	return c.DiffFormalContext(context.Background(), e, x, Budget{})
}

// DiffFormalContext differentiates e while honoring ctx and budget, retaining
// unsupported derivatives as unevaluated Derivative nodes.
func (c *Context) DiffFormalContext(ctx context.Context, e, x Expr, budget Budget) (Expr, error) {
	c.check(e, x)
	if x.Kind() != Symbol {
		return Expr{}, newError(ErrorMalformed, "differentiate", "variable must be a symbol")
	}
	bs, err := newBudgetState(ctx, c, "differentiate formal", budget)
	if err != nil {
		return Expr{}, err
	}
	if d, err := c.diffWithBudgetState(e, x, bs); err == nil {
		return d, nil
	} else if !errors.Is(err, ErrUnsupported) {
		return Expr{}, err
	}
	// Walk and fall back to unevaluated Derivative on unsupported function calls.
	var walk func(Expr) (Expr, error)
	walk = func(a Expr) (Expr, error) {
		if d, err := c.diffWithBudgetState(a, x, bs); err == nil {
			return d, nil
		} else if !errors.Is(err, ErrUnsupported) {
			return Expr{}, err
		}
		switch a.Kind() {
		case Undefined:
			return Expr{}, newError(ErrorUndefined, "differentiate", "undefined expression")
		case Sum:
			terms := make([]Expr, len(a.n.args))
			for i, v := range a.n.args {
				dv, err := walk(v)
				if err != nil {
					return Expr{}, err
				}
				terms[i] = dv
			}
			return c.Add(terms...), nil
		case Product:
			terms := []Expr{}
			for i, v := range a.n.args {
				dv, err := walk(v)
				if err != nil {
					return Expr{}, err
				}
				if isNum(dv, 0) {
					continue
				}
				f := a.Args()
				f[i] = dv
				terms = append(terms, c.Mul(f...))
			}
			return c.Add(terms...), nil
		case Function:
			return c.Derivative(a, x, 1), nil
		default:
			return c.Derivative(a, x, 1), nil
		}
	}
	return walk(e)
}

// EvaluateDerivatives evaluates all unevaluated Derivative(...) nodes in e.
func (c *Context) EvaluateDerivatives(e Expr) (Expr, error) {
	return c.EvaluateDerivativesContext(context.Background(), e, Budget{})
}

// EvaluateDerivativesContext evaluates unevaluated derivatives while honoring
// ctx and one shared resource budget for the complete traversal.
func (c *Context) EvaluateDerivativesContext(ctx context.Context, e Expr, budget Budget) (Expr, error) {
	c.check(e)
	bs, err := newBudgetState(ctx, c, "evaluate derivatives", budget)
	if err != nil {
		return Expr{}, err
	}
	var eval func(Expr, int) (Expr, error)
	eval = func(a Expr, depth int) (Expr, error) {
		if err := bs.checkDepth(depth); err != nil {
			return Expr{}, err
		}
		if err := bs.visitNode(); err != nil {
			return Expr{}, err
		}
		if err := bs.consumeWork(1); err != nil {
			return Expr{}, err
		}
		if len(a.n.args) == 0 {
			return a, nil
		}
		if a.Kind() == Function && a.Name() == "Derivative" {
			order, err := derivativeOrder(a)
			if err != nil {
				return Expr{}, err
			}
			inner, err := eval(a.n.args[0], depth+1)
			if err != nil {
				return Expr{}, err
			}
			v := a.n.args[1]
			cur := inner
			for i := 0; i < order; i++ {
				cur, err = c.diffWithBudgetState(cur, v, bs)
				if err != nil {
					return Expr{}, err
				}
			}
			return cur, nil
		}
		args := a.Args()
		for i, ch := range args {
			if a.Kind() == Binder && i == 0 {
				continue
			}
			v, err := eval(ch, depth+1)
			if err != nil {
				return Expr{}, err
			}
			args[i] = v
		}
		return c.rebuild(a, args), nil
	}
	return eval(e, 1)
}

// DiffConditional differentiates e with respect to x and records explicit
// domain conditions (such as base > 0 for variable exponents and arg != 0 for
// log) in ModeStrict when not already proven by c's assumptions.
func (c *Context) DiffConditional(e, x Expr, mode RewriteMode) (ConditionalResult, error) {
	c.check(e, x)
	return c.diffConditionalWith(e, x, mode, nil)
}

// DiffConditional differentiates e with respect to x under s's scoped assumptions.
func (s *Scope) DiffConditional(e, x Expr, mode RewriteMode) (ConditionalResult, error) {
	s.c.check(e, x)
	return s.c.diffConditionalWith(e, x, mode, s)
}

func (c *Context) diffConditionalWith(e, x Expr, mode RewriteMode, s *Scope) (ConditionalResult, error) {
	d, err := c.Diff(e, x)
	if err != nil {
		return ConditionalResult{}, err
	}
	if mode == ModeFormal {
		return ConditionalResult{Expr: d}, nil
	}
	condSeen := map[Condition]bool{}
	var conds []Condition
	addCond := func(kind ConditionKind, target Expr) {
		cond := Condition{Kind: kind, Expr: target}
		if !condSeen[cond] {
			condSeen[cond] = true
			conds = append(conds, cond)
		}
	}
	var walk func(Expr)
	walk = func(a Expr) {
		switch a.Kind() {
		case Power:
			b, p := a.n.args[0], a.n.args[1]
			if c.dependsOn(p, x) {
				if c.askWith(b, PropPositive, s) != True {
					addCond(CondPositive, b)
				}
			}
		case Function:
			if len(a.n.args) == 1 && c.dependsOn(a.n.args[0], x) {
				u := a.n.args[0]
				switch a.Name() {
				case "log":
					if c.askWith(u, PropNonzero, s) != True {
						addCond(CondNonzero, u)
					}
				case "tan":
					cosU := c.Call("cos", u)
					if c.askWith(cosU, PropNonzero, s) != True {
						addCond(CondNonzero, cosU)
					}
				}
			}
		}
		for _, ch := range a.n.args {
			walk(ch)
		}
	}
	walk(e)
	sortConditions(conds)
	return ConditionalResult{Expr: d, Conditions: conds}, nil
}

func (c *Context) dependsOn(e, x Expr) bool {
	if e.Equal(x) {
		return true
	}
	if e.Kind() == Binder && e.n.args[0].Equal(x) {
		return false
	}
	for _, a := range e.n.args {
		if c.dependsOn(a, x) {
			return true
		}
	}
	return false
}

// Gradient returns the vector of partial derivatives [∂e/∂v_0, ..., ∂e/∂v_{k-1}].
func (c *Context) Gradient(e Expr, vars []Expr) ([]Expr, error) {
	return c.GradientContext(context.Background(), e, vars, Budget{})
}

// GradientContext returns the gradient while honoring ctx and one shared budget.
func (c *Context) GradientContext(ctx context.Context, e Expr, vars []Expr, budget Budget) ([]Expr, error) {
	c.check(e)
	c.check(vars...)
	bs, err := newBudgetState(ctx, c, "gradient", budget)
	if err != nil {
		return nil, err
	}
	out := make([]Expr, len(vars))
	for i, v := range vars {
		if v.Kind() != Symbol {
			return nil, newError(ErrorMalformed, "gradient", "variables must be symbols")
		}
		d, err := c.diffWithBudgetState(e, v, bs)
		if err != nil {
			return nil, err
		}
		out[i] = d
	}
	return out, nil
}

// Jacobian returns the m x n matrix where entry [i][j] is ∂exprs[i]/∂vars[j].
func (c *Context) Jacobian(exprs, vars []Expr) ([][]Expr, error) {
	return c.JacobianContext(context.Background(), exprs, vars, Budget{})
}

// JacobianContext returns the Jacobian while honoring ctx and one shared budget.
func (c *Context) JacobianContext(ctx context.Context, exprs, vars []Expr, budget Budget) ([][]Expr, error) {
	c.check(exprs...)
	c.check(vars...)
	bs, err := newBudgetState(ctx, c, "jacobian", budget)
	if err != nil {
		return nil, err
	}
	for _, v := range vars {
		if v.Kind() != Symbol {
			return nil, newError(ErrorMalformed, "jacobian", "variables must be symbols")
		}
	}
	out := make([][]Expr, len(exprs))
	for i, e := range exprs {
		row := make([]Expr, len(vars))
		for j, v := range vars {
			d, err := c.diffWithBudgetState(e, v, bs)
			if err != nil {
				return nil, err
			}
			row[j] = d
		}
		out[i] = row
	}
	return out, nil
}

// Hessian returns the n x n matrix of second partial derivatives ∂²e/(∂v_i ∂v_j).
func (c *Context) Hessian(e Expr, vars []Expr) ([][]Expr, error) {
	return c.HessianContext(context.Background(), e, vars, Budget{})
}

// HessianContext returns the Hessian while honoring ctx and one shared budget.
func (c *Context) HessianContext(ctx context.Context, e Expr, vars []Expr, budget Budget) ([][]Expr, error) {
	c.check(e)
	c.check(vars...)
	bs, err := newBudgetState(ctx, c, "hessian", budget)
	if err != nil {
		return nil, err
	}
	for _, v := range vars {
		if v.Kind() != Symbol {
			return nil, newError(ErrorMalformed, "hessian", "variables must be symbols")
		}
	}
	grad := make([]Expr, len(vars))
	for i, v := range vars {
		grad[i], err = c.diffWithBudgetState(e, v, bs)
		if err != nil {
			return nil, err
		}
	}
	out := make([][]Expr, len(vars))
	for i, d := range grad {
		out[i] = make([]Expr, len(vars))
		for j, v := range vars {
			out[i][j], err = c.diffWithBudgetState(d, v, bs)
			if err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// EvalComplex evaluates e in the complex128 domain using principal branches;
// non-finite results return ErrUndefined.
func (c *Context) EvalComplex(e Expr, values map[string]complex128) (complex128, error) {
	return c.EvalComplexContext(context.Background(), e, values, Budget{})
}

// EvalComplexContext evaluates e in the complex128 domain while honoring ctx
// cancellation and per-operation resource budgets.
func (c *Context) EvalComplexContext(ctx context.Context, e Expr, values map[string]complex128, budget Budget) (complex128, error) {
	c.check(e)
	bs, err := newBudgetState(ctx, c, "evaluate complex", budget)
	if err != nil {
		return 0, err
	}
	memo := map[Expr]complex128{}
	var eval func(Expr, int) (complex128, error)
	eval = func(a Expr, depth int) (complex128, error) {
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
		var v complex128
		switch a.Kind() {
		case Number:
			f, _ := a.n.ratView().Float64()
			v = complex(f, 0)
		case Constant:
			switch a.n.name {
			case ConstPi:
				v = complex(math.Pi, 0)
			case ConstE:
				v = complex(math.E, 0)
			case ConstI:
				v = 1i
			default:
				return 0, errorf(ErrorUndefined, "evaluate complex", "non-finite constant %s", a.n.name)
			}
		case Symbol:
			var ok bool
			v, ok = values[a.Name()]
			if !ok {
				return 0, errorf(ErrorMalformed, "evaluate complex", "missing value for %s", a.Name())
			}
		case Undefined:
			return 0, newError(ErrorUndefined, "evaluate complex", "undefined expression")
		default:
			args := make([]complex128, len(a.n.args))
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
				v = cmplx.Pow(args[0], args[1])
			case Function:
				if len(args) != 1 {
					return 0, errorf(ErrorUnsupported, "evaluate complex", "function arity for %s", a.Name())
				}
				n := args[0]
				switch a.Name() {
				case "sin":
					v = cmplx.Sin(n)
				case "cos":
					v = cmplx.Cos(n)
				case "tan":
					v = cmplx.Tan(n)
				case "exp":
					v = cmplx.Exp(n)
				case "log":
					v = cmplx.Log(n)
				case "abs":
					v = complex(cmplx.Abs(n), 0)
				case "sinh":
					v = cmplx.Sinh(n)
				case "cosh":
					v = cmplx.Cosh(n)
				case "tanh":
					v = cmplx.Tanh(n)
				case "asin":
					v = cmplx.Asin(n)
				case "acos":
					v = cmplx.Acos(n)
				case "atan":
					v = cmplx.Atan(n)
				case "asinh":
					v = cmplx.Asinh(n)
				case "acosh":
					v = cmplx.Acosh(n)
				case "atanh":
					v = cmplx.Atanh(n)
				default:
					return 0, errorf(ErrorUnsupported, "evaluate complex", "function %s", a.Name())
				}
			default:
				return 0, newError(ErrorMalformed, "evaluate complex", "invalid expression")
			}
		}
		if cmplx.IsNaN(v) || cmplx.IsInf(v) {
			return 0, errorf(ErrorUndefined, "evaluate complex", "non-finite complex result for %s", a)
		}
		memo[a] = v
		return v, nil
	}
	return eval(e, 1)
}
