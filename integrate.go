package gosym

import (
	"context"
)

// Integrate computes a principal elementary antiderivative F(x) of e with
// respect to x under ModeStrict, using the standard CAS convention that the
// constant of integration C is omitted (C = 0) so dF/dx == e on the valid
// domain. Callers requiring an explicit constant may add a symbol C.
//
// Supported families: constants, polynomials, linear combinations, affine
// powers (a*x+b)^n, selected exp/log/trig/hyperbolic functions with affine
// arguments, and 1/(1+(a*x+b)^2). Unsupported integrands return ErrUnsupported.
func (c *Context) Integrate(e, x Expr) (ConditionalResult, error) {
	return c.IntegrateContext(context.Background(), e, x, ModeStrict, Budget{})
}

// Integrate computes a principal elementary antiderivative under s's scoped
// assumptions and the specified RewriteMode.
func (s *Scope) Integrate(e, x Expr, mode RewriteMode) (ConditionalResult, error) {
	s.c.check(e, x)
	return s.c.integrateWith(context.Background(), e, x, mode, Budget{}, s)
}

// IntegrateContext computes an elementary antiderivative while honoring ctx
// cancellation, RewriteMode, and per-operation resource budgets.
func (c *Context) IntegrateContext(ctx context.Context, e, x Expr, mode RewriteMode, budget Budget) (ConditionalResult, error) {
	c.check(e, x)
	return c.integrateWith(ctx, e, x, mode, budget, nil)
}

func (c *Context) integrateWith(ctx context.Context, e, x Expr, mode RewriteMode, budget Budget, s *Scope) (ConditionalResult, error) {
	c.check(e, x)
	if x.Kind() != Symbol {
		return ConditionalResult{}, newError(ErrorMalformed, "integrate", "variable must be a symbol")
	}
	bs, err := newBudgetState(ctx, c, "integrate", budget)
	if err != nil {
		return ConditionalResult{}, err
	}

	condSeen := map[Condition]bool{}
	var conds []Condition
	addCond := func(kind ConditionKind, target Expr) {
		if mode == ModeFormal {
			return
		}
		cond := Condition{Kind: kind, Expr: target}
		if !condSeen[cond] {
			condSeen[cond] = true
			conds = append(conds, cond)
		}
	}

	var integ func(Expr, int) (Expr, error)
	integ = func(a Expr, depth int) (Expr, error) {
		if err := bs.checkDepth(depth); err != nil {
			return Expr{}, err
		}
		if err := bs.visitNode(); err != nil {
			return Expr{}, err
		}
		if err := bs.consumeWork(1); err != nil {
			return Expr{}, err
		}
		if a.Kind() == Undefined || isInfinity(a) {
			return Expr{}, newError(ErrorUndefined, "integrate", "undefined or infinite integrand")
		}
		// Constant with respect to x.
		if !c.dependsOn(a, x) {
			return c.Mul(a, x), nil
		}
		// Plain variable x.
		if a.Equal(x) {
			return c.Mul(c.Rat(c.Int(1).n.ratView().Quo(c.Int(1).n.ratView(), c.Int(2).n.ratView())), c.Pow(x, c.Int(2))), nil
		}

		// Linearity over Sum.
		if a.Kind() == Sum {
			terms := make([]Expr, len(a.n.args))
			for i, term := range a.n.args {
				it, err := integ(term, depth+1)
				if err != nil {
					return Expr{}, err
				}
				terms[i] = it
			}
			return c.Add(terms...), nil
		}

		// Constant factor extraction over Product.
		if a.Kind() == Product {
			var constFactors, varFactors []Expr
			for _, f := range a.n.args {
				if c.dependsOn(f, x) {
					varFactors = append(varFactors, f)
				} else {
					constFactors = append(constFactors, f)
				}
			}
			if len(constFactors) > 0 && len(varFactors) > 0 {
				vExpr := c.Mul(varFactors...)
				iv, err := integ(vExpr, depth+1)
				if err != nil {
					return Expr{}, err
				}
				return c.Mul(append(constFactors, iv)...), nil
			}
			// Try polynomial expansion for products of sums, e.g. (x+1)*(x-2).
			expanded, expandErr := c.expandWithBudgetState(a, bs, 2048)
			if expandErr != nil {
				return Expr{}, expandErr
			}
			if !expanded.Equal(a) {
				return integ(expanded, depth+1)
			}
		}

		// Power rules.
		if a.Kind() == Power {
			base, exp := a.n.args[0], a.n.args[1]

			// (a*x + b)^n where n is constant wrt x.
			if !c.dependsOn(exp, x) {
				if slope, _, ok := c.extractLinear(base, x); ok {
					if c.askWith(slope, PropNonzero, s) != True {
						addCond(CondNonzero, slope)
					}
					if isNum(exp, -1) {
						if c.askWith(base, PropNonzero, s) != True {
							addCond(CondNonzero, base)
						}
						return c.Div(c.Call("log", base), slope), nil
					}
					nPlus1 := c.Add(exp, c.Int(1))
					if isNum(nPlus1, 0) {
						if c.askWith(base, PropNonzero, s) != True {
							addCond(CondNonzero, base)
						}
						return c.Div(c.Call("log", base), slope), nil
					}
					if c.askWith(nPlus1, PropNonzero, s) != True {
						addCond(CondNonzero, nPlus1)
					}
					return c.Div(c.Pow(base, nPlus1), c.Mul(slope, nPlus1)), nil
				}

				// 1 / (1 + (a*x + b)^2) -> atan(a*x + b) / a
				if isNum(exp, -1) {
					if u, slope, ok := c.matchOnePlusSquare(base, x); ok {
						if c.askWith(slope, PropNonzero, s) != True {
							addCond(CondNonzero, slope)
						}
						return c.Div(c.Call("atan", u), slope), nil
					}
				}

				// sec^2(a*x+b) = cos(a*x+b)^(-2) -> tan(a*x+b)/a
				// sech^2(a*x+b) = cosh(a*x+b)^(-2) -> tanh(a*x+b)/a
				if isNum(exp, -2) && base.Kind() == Function && len(base.n.args) == 1 {
					if slope, _, ok := c.extractLinear(base.n.args[0], x); ok {
						if c.askWith(slope, PropNonzero, s) != True {
							addCond(CondNonzero, slope)
						}
						switch base.Name() {
						case "cos":
							if c.askWith(base, PropNonzero, s) != True {
								addCond(CondNonzero, base)
							}
							return c.Div(c.Call("tan", base.n.args[0]), slope), nil
						case "cosh":
							return c.Div(c.Call("tanh", base.n.args[0]), slope), nil
						}
					}
				}

				// Expand nonnegative integer powers of sums (polynomials).
				if n, ok := exp.Int64(); ok && n >= 2 && base.Kind() == Sum {
					expanded, expandErr := c.expandWithBudgetState(a, bs, 2048)
					if expandErr != nil {
						return Expr{}, expandErr
					}
					if !expanded.Equal(a) {
						return integ(expanded, depth+1)
					}
				}
			}

			// Exponential with constant base: base^(a*x + b) -> base^(a*x+b) / (a * log(base))
			if !c.dependsOn(base, x) {
				if slope, _, ok := c.extractLinear(exp, x); ok {
					if c.askWith(base, PropPositive, s) != True {
						addCond(CondPositive, base)
					}
					logBase := c.Call("log", base)
					if c.askWith(logBase, PropNonzero, s) != True {
						addCond(CondNonzero, logBase)
					}
					if c.askWith(slope, PropNonzero, s) != True {
						addCond(CondNonzero, slope)
					}
					return c.Div(a, c.Mul(slope, logBase)), nil
				}
			}
		}

		// Selected elementary functions with affine argument u = a*x + b.
		if a.Kind() == Function && len(a.n.args) == 1 {
			u := a.n.args[0]
			if slope, _, ok := c.extractLinear(u, x); ok {
				if c.askWith(slope, PropNonzero, s) != True {
					addCond(CondNonzero, slope)
				}
				switch a.Name() {
				case "exp":
					return c.Div(c.Call("exp", u), slope), nil
				case "sin":
					return c.Div(c.Neg(c.Call("cos", u)), slope), nil
				case "cos":
					return c.Div(c.Call("sin", u), slope), nil
				case "sinh":
					return c.Div(c.Call("cosh", u), slope), nil
				case "cosh":
					return c.Div(c.Call("sinh", u), slope), nil
				case "log":
					if c.askWith(u, PropPositive, s) != True {
						addCond(CondPositive, u)
					}
					return c.Div(c.Sub(c.Mul(u, c.Call("log", u)), u), slope), nil
				}
			}
		}

		return Expr{}, errorf(ErrorUnsupported, "integrate", "unsupported integrand: %s", a)
	}

	res, err := integ(e, 1)
	if err != nil {
		return ConditionalResult{}, err
	}
	sortConditions(conds)
	return ConditionalResult{Expr: res, Conditions: conds}, nil
}

// extractLinear checks whether u is affine in x: u = slope*x + intercept,
// with slope and intercept free of x and slope not identically zero.
func (c *Context) extractLinear(u, x Expr) (slope, intercept Expr, ok bool) {
	if u.Equal(x) {
		return c.Int(1), c.Int(0), true
	}
	if !c.dependsOn(u, x) {
		return Expr{}, Expr{}, false
	}
	switch u.Kind() {
	case Product:
		var consts []Expr
		xCount := 0
		for _, f := range u.n.args {
			if f.Equal(x) {
				xCount++
			} else if !c.dependsOn(f, x) {
				consts = append(consts, f)
			} else {
				return Expr{}, Expr{}, false
			}
		}
		if xCount != 1 {
			return Expr{}, Expr{}, false
		}
		if len(consts) == 0 {
			return c.Int(1), c.Int(0), true
		}
		return c.Mul(consts...), c.Int(0), true
	case Sum:
		var slopes, intercepts []Expr
		for _, term := range u.n.args {
			if !c.dependsOn(term, x) {
				intercepts = append(intercepts, term)
				continue
			}
			s, ic, ok := c.extractLinear(term, x)
			if !ok {
				return Expr{}, Expr{}, false
			}
			slopes = append(slopes, s)
			if !isNum(ic, 0) {
				intercepts = append(intercepts, ic)
			}
		}
		if len(slopes) == 0 {
			return Expr{}, Expr{}, false
		}
		sl := c.Add(slopes...)
		if isNum(sl, 0) {
			return Expr{}, Expr{}, false
		}
		ic := c.Int(0)
		if len(intercepts) > 0 {
			ic = c.Add(intercepts...)
		}
		return sl, ic, true
	default:
		return Expr{}, Expr{}, false
	}
}

func (c *Context) matchOnePlusSquare(e, x Expr) (u, slope Expr, ok bool) {
	if e.Kind() != Sum || len(e.n.args) != 2 {
		return Expr{}, Expr{}, false
	}
	a, b := e.n.args[0], e.n.args[1]
	var sq Expr
	if isNum(a, 1) {
		sq = b
	} else if isNum(b, 1) {
		sq = a
	} else {
		return Expr{}, Expr{}, false
	}
	if sq.Kind() == Power && isNum(sq.n.args[1], 2) {
		if sl, _, ok := c.extractLinear(sq.n.args[0], x); ok {
			return sq.n.args[0], sl, true
		}
	}
	return Expr{}, Expr{}, false
}
