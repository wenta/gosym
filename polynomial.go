package gosym

import (
	"context"
	"math/big"
)

const MaxPolynomialDegree = 256

// Polynomial represents a univariate polynomial over Q, low degree first.
// Coefficients are immutable from callers' perspective.
type Polynomial struct{ coeff []*big.Rat }

func poly(cs []*big.Rat) Polynomial {
	for len(cs) > 0 && cs[len(cs)-1].Sign() == 0 {
		cs = cs[:len(cs)-1]
	}
	return Polynomial{cs}
}
func (p Polynomial) Degree() int { return len(p.coeff) - 1 }
func (p Polynomial) Coeff(i int) *big.Rat {
	if i < 0 || i >= len(p.coeff) {
		return new(big.Rat)
	}
	return new(big.Rat).Set(p.coeff[i])
}
func zeroes(n int) []*big.Rat {
	cs := make([]*big.Rat, n)
	for i := range cs {
		cs[i] = new(big.Rat)
	}
	return cs
}
func (p Polynomial) Add(q Polynomial) Polynomial {
	n := max(len(p.coeff), len(q.coeff))
	cs := zeroes(n)
	for i := range cs {
		cs[i].Add(p.Coeff(i), q.Coeff(i))
	}
	return poly(cs)
}
func (p Polynomial) Mul(q Polynomial) (Polynomial, error) {
	return p.mulBudget(q, nil)
}
func (p Polynomial) mulBudget(q Polynomial, bs *budgetState) (Polynomial, error) {
	if p.Degree() < 0 || q.Degree() < 0 {
		return Polynomial{}, nil
	}
	n := p.Degree() + q.Degree()
	if n > MaxPolynomialDegree {
		return Polynomial{}, newError(ErrorBudgetExceeded, "polynomial multiply", "degree limit exceeded")
	}
	cs := zeroes(n + 1)
	for i, a := range p.coeff {
		if bs != nil {
			if err := bs.consumeWork(len(q.coeff)); err != nil {
				return Polynomial{}, err
			}
		}
		for j, b := range q.coeff {
			cs[i+j].Add(cs[i+j], new(big.Rat).Mul(a, b))
			if bs != nil {
				if err := bs.checkRatBits(cs[i+j]); err != nil {
					return Polynomial{}, err
				}
			}
		}
	}
	return poly(cs), nil
}
func (p Polynomial) DivRem(q Polynomial) (Polynomial, Polynomial, error) {
	return p.DivRemContext(context.Background(), q, Budget{})
}

// DivRemContext computes exact polynomial quotient and remainder while honoring
// ctx cancellation and per-operation resource budgets.
func (p Polynomial) DivRemContext(ctx context.Context, q Polynomial, budget Budget) (Polynomial, Polynomial, error) {
	bs, err := newBudgetState(ctx, nil, "polynomial divide", budget)
	if err != nil {
		return Polynomial{}, Polynomial{}, err
	}
	return p.divRemBudget(q, bs)
}

func (p Polynomial) divRemBudget(q Polynomial, bs *budgetState) (Polynomial, Polynomial, error) {
	if q.Degree() < 0 {
		return Polynomial{}, Polynomial{}, newError(ErrorUndefined, "polynomial divide", "division by zero polynomial")
	}
	if p.Degree() < q.Degree() {
		return Polynomial{}, p, nil
	}
	cs := zeroes(p.Degree() - q.Degree() + 1)
	r := zeroes(len(p.coeff))
	for i := range r {
		r[i].Set(p.coeff[i])
	}
	for k := len(cs) - 1; k >= 0; k-- {
		if bs != nil {
			if err := bs.consumeWork(len(q.coeff)); err != nil {
				return Polynomial{}, Polynomial{}, err
			}
		}
		a := new(big.Rat).Quo(r[k+q.Degree()], q.coeff[q.Degree()])
		if bs != nil {
			if err := bs.checkRatBits(a); err != nil {
				return Polynomial{}, Polynomial{}, err
			}
		}
		cs[k].Set(a)
		for j, b := range q.coeff {
			r[k+j].Sub(r[k+j], new(big.Rat).Mul(a, b))
			if bs != nil {
				if err := bs.checkRatBits(r[k+j]); err != nil {
					return Polynomial{}, Polynomial{}, err
				}
			}
		}
	}
	return poly(cs), poly(r), nil
}

func (p Polynomial) GCD(q Polynomial) Polynomial {
	g, _ := p.GCDContext(context.Background(), q, Budget{})
	return g
}

// GCDContext computes the monic polynomial GCD while honoring ctx cancellation
// and per-operation resource budgets.
func (p Polynomial) GCDContext(ctx context.Context, q Polynomial, budget Budget) (Polynomial, error) {
	bs, err := newBudgetState(ctx, nil, "polynomial gcd", budget)
	if err != nil {
		return Polynomial{}, err
	}
	for q.Degree() >= 0 {
		if err := bs.consumeWork(1); err != nil {
			return Polynomial{}, err
		}
		_, r, err := p.divRemBudget(q, bs)
		if err != nil {
			return Polynomial{}, err
		}
		p, q = q, r
	}
	if p.Degree() < 0 {
		return p, nil
	}
	cs := zeroes(len(p.coeff))
	for i, a := range p.coeff {
		cs[i].Quo(a, p.coeff[p.Degree()])
		if err := bs.checkRatBits(cs[i]); err != nil {
			return Polynomial{}, err
		}
	}
	return poly(cs), nil
}

func (c *Context) AsPolynomial(e, x Expr) (Polynomial, error) {
	return c.AsPolynomialContext(context.Background(), e, x, Budget{})
}

// AsPolynomialContext converts an expression to a univariate polynomial over Q
// while honoring ctx cancellation and per-operation resource budgets.
func (c *Context) AsPolynomialContext(ctx context.Context, e, x Expr, budget Budget) (Polynomial, error) {
	c.check(e, x)
	if x.Kind() != Symbol {
		return Polynomial{}, newError(ErrorMalformed, "as polynomial", "variable must be a symbol")
	}
	bs, err := newBudgetState(ctx, c, "as polynomial", budget)
	if err != nil {
		return Polynomial{}, err
	}
	memo := map[Expr]Polynomial{}
	var convert func(Expr, int) (Polynomial, error)
	convert = func(a Expr, depth int) (Polynomial, error) {
		if err := bs.checkDepth(depth); err != nil {
			return Polynomial{}, err
		}
		if p, ok := memo[a]; ok {
			return p, nil
		}
		if err := bs.visitNode(); err != nil {
			return Polynomial{}, err
		}
		if err := bs.consumeWork(1); err != nil {
			return Polynomial{}, err
		}
		if err := bs.checkExprBits(a); err != nil {
			return Polynomial{}, err
		}
		var p Polynomial
		switch a.Kind() {
		case Number:
			p = poly([]*big.Rat{a.n.ratView()})
		case Symbol:
			if !a.Equal(x) {
				return p, errorf(ErrorUnsupported, "as polynomial", "non-rational coefficient: %s", a)
			}
			p = poly([]*big.Rat{new(big.Rat), big.NewRat(1, 1)})
		case Sum, Product:
			if a.Kind() == Product {
				p = poly([]*big.Rat{big.NewRat(1, 1)})
			}
			for _, b := range a.n.args {
				q, err := convert(b, depth+1)
				if err != nil {
					return p, err
				}
				if a.Kind() == Sum {
					p = p.Add(q)
					if err := bs.checkPolyBits(p); err != nil {
						return p, err
					}
				} else {
					p, err = p.mulBudget(q, bs)
					if err != nil {
						return p, err
					}
				}
			}
		case Power:
			n, ok := integer(a.n.args[1])
			if !ok || n < 0 {
				return p, newError(ErrorUnsupported, "as polynomial", "exponent is not a supported nonnegative integer")
			}
			if n > MaxPolynomialDegree {
				return p, newError(ErrorBudgetExceeded, "as polynomial", "degree limit exceeded")
			}
			q, err := convert(a.n.args[0], depth+1)
			if err != nil {
				return p, err
			}
			p = poly([]*big.Rat{big.NewRat(1, 1)})
			for n > 0 {
				if n&1 != 0 {
					p, err = p.mulBudget(q, bs)
					if err != nil {
						return p, err
					}
				}
				n /= 2
				if n > 0 {
					q, err = q.mulBudget(q, bs)
					if err != nil {
						return p, err
					}
				}
			}
		default:
			return p, errorf(ErrorUnsupported, "as polynomial", "not a polynomial: %s", a)
		}
		if err := bs.checkPolyBits(p); err != nil {
			return p, err
		}
		memo[a] = p
		return p, nil
	}
	return convert(e, 1)
}
func (p Polynomial) Expr(c *Context, x Expr) Expr {
	c.check(x)
	var terms []Expr
	for i, a := range p.coeff {
		if a.Sign() != 0 {
			terms = append(terms, c.Mul(c.Rat(a), c.Pow(x, c.Int(int64(i)))))
		}
	}
	return c.Add(terms...)
}

// RationalRootsLowDegree solves degree one and two over Q. A non-square
// discriminant yields no rational roots, not a claim about real/complex roots.
func (p Polynomial) RationalRootsLowDegree() ([]*big.Rat, error) {
	switch p.Degree() {
	case -1:
		return nil, newError(ErrorUnsupported, "rational roots", "zero polynomial has infinitely many roots")
	case 0:
		return nil, nil
	case 1:
		return []*big.Rat{new(big.Rat).Quo(new(big.Rat).Neg(p.coeff[0]), p.coeff[1])}, nil
	case 2:
		a, b, c := p.coeff[2], p.coeff[1], p.coeff[0]
		d := new(big.Rat).Sub(new(big.Rat).Mul(b, b), new(big.Rat).Mul(big.NewRat(4, 1), new(big.Rat).Mul(a, c)))
		if d.Sign() < 0 {
			return nil, nil
		}
		n, m := new(big.Int).Sqrt(d.Num()), new(big.Int).Sqrt(d.Denom())
		if new(big.Int).Mul(n, n).Cmp(d.Num()) != 0 || new(big.Int).Mul(m, m).Cmp(d.Denom()) != 0 {
			return nil, nil
		}
		s := new(big.Rat).SetFrac(n, m)
		den := new(big.Rat).Mul(big.NewRat(2, 1), a)
		minusB := new(big.Rat).Neg(b)
		r1 := new(big.Rat).Quo(new(big.Rat).Sub(minusB, s), den)
		r2 := new(big.Rat).Quo(new(big.Rat).Add(minusB, s), den)
		if r1.Cmp(r2) == 0 {
			return []*big.Rat{r1}, nil
		}
		if r1.Cmp(r2) > 0 {
			r1, r2 = r2, r1
		}
		return []*big.Rat{r1, r2}, nil
	default:
		return nil, newError(ErrorUnsupported, "rational roots", "only degree <= 2 is supported")
	}
}
