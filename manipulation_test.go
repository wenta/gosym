package gosym

import (
	"context"
	"errors"
	"math"
	"math/big"
	"math/rand"
	"testing"
)

func TestBindersAlphaEquivalenceCaptureAvoidanceAndNonCommMul(t *testing.T) {
	c := New()
	x, y, z := c.Symbol("x"), c.Symbol("y"), c.Symbol("z")
	A, B := c.Symbol("A"), c.Symbol("B")

	lam1 := c.Lambda(x, c.Add(x, y))
	lam2 := c.Lambda(z, c.Add(z, y))
	lam3 := c.Lambda(y, c.Add(y, y))

	free := c.FreeSymbols(lam1)
	if len(free) != 1 || !free[0].Equal(y) {
		t.Fatalf("FreeSymbols(lambda(x, x+y)) = %v, want [y]", free)
	}
	bound := c.BoundSymbols(lam1)
	if len(bound) != 1 || !bound[0].Equal(x) {
		t.Fatalf("BoundSymbols(lambda(x, x+y)) = %v, want [x]", bound)
	}

	if !c.AlphaEqual(lam1, lam2) {
		t.Fatalf("expected AlphaEqual(%s, %s) == true", lam1, lam2)
	}
	if c.AlphaEqual(lam1, lam3) {
		t.Fatalf("expected AlphaEqual(%s, %s) == false", lam1, lam3)
	}

	// Capture-avoiding substitution: (lambda(x, x + y))[y := x] must rename bound x.
	sub := c.Substitute(lam1, map[Expr]Expr{y: x})
	wantAlpha := c.Lambda(z, c.Add(z, x))
	if !c.AlphaEqual(sub, wantAlpha) {
		t.Fatalf("capture-avoiding substitute got %s, want alpha-equal to %s", sub, wantAlpha)
	}
	if sub.Args()[0].Equal(x) {
		t.Fatalf("bound variable x was captured: %s", sub)
	}

	// Noncommutative multiplication preserves order and separates from scalar Mul.
	ab := c.NonCommMul(A, B)
	ba := c.NonCommMul(B, A)
	if ab.Equal(ba) {
		t.Fatal("NonCommMul unexpectedly commuted A and B")
	}
	scaled := c.NonCommMul(c.Int(2), A, c.Int(3), B)
	if !scaled.Equal(c.NonCommMul(c.Int(6), A, B)) {
		t.Fatalf("scalar extraction in NonCommMul failed: %s", scaled)
	}
	if !c.NonCommMul(A, c.Int(0), B).Equal(c.Int(0)) {
		t.Fatal("NonCommMul with 0 did not yield 0")
	}

	// Round-trip via text, DAG JSON, and Import.
	for _, expr := range []Expr{lam1, scaled} {
		if parsed := c.MustParse(expr.String()); !parsed.Equal(expr) {
			t.Fatalf("parse round-trip mismatch for %s: got %s", expr, parsed)
		}
		raw, err := c.MarshalDAG(expr)
		if err != nil {
			t.Fatal(err)
		}
		c2 := New()
		unm, err := c2.UnmarshalDAG(raw)
		if err != nil {
			t.Fatal(err)
		}
		imp, err := c2.Import(expr)
		if err != nil || !unm.Equal(imp) {
			t.Fatalf("interchange mismatch: %s vs %s (%v)", unm, imp, err)
		}
	}
}

func TestPatternMatchingAndSubstitutions(t *testing.T) {
	c := New()
	x, y, z := c.Symbol("x"), c.Symbol("y"), c.Symbol("z")
	A, B, C := c.Symbol("A"), c.Symbol("B"), c.Symbol("C")

	// Non-linear wildcard matching.
	patSame := PatCall("f", Wild("a"), Wild("a"))
	if m, ok := c.Match(c.Call("f", x, x), patSame); !ok || !m.Bindings["a"].Equal(x) {
		t.Fatalf("expected match for f(x, x), got %+v %v", m, ok)
	}
	if _, ok := c.Match(c.Call("f", x, y), patSame); ok {
		t.Fatal("f(x, y) should not match f(a, a)")
	}

	// Commutative sequence matching.
	patSum := PatAdd(Exact(x), WildSeq("rest", 1))
	m, ok := c.Match(c.Add(x, y, z), patSum)
	if !ok || len(m.SeqBindings["rest"]) != 2 {
		t.Fatalf("commutative seq match failed: %+v %v", m, ok)
	}

	// Ordered sequence matching on NonCommProduct.
	patNC := PatNCMul(Exact(A), WildSeq("mid", 1), Exact(C))
	mNC, ok := c.Match(c.NonCommMul(A, B, x, C), patNC)
	if !ok || len(mNC.SeqBindings["mid"]) != 2 || !mNC.SeqBindings["mid"][0].Equal(B) {
		t.Fatalf("ordered seq match failed: %+v %v", mNC, ok)
	}
	if _, ok := c.Match(c.NonCommMul(C, B, A), patNC); ok {
		t.Fatal("noncommutative sequence match ignored order")
	}

	// Structural Replace, SubstituteAll, and SubstituteOrdered.
	expr := c.Add(c.Pow(c.Call("sin", x), c.Int(2)), c.Call("sin", x))
	u := c.Symbol("u")
	if got := c.SubstituteAll(expr, map[Expr]Expr{c.Call("sin", x): u}); !got.Equal(c.Add(c.Pow(u, c.Int(2)), u)) {
		t.Fatalf("SubstituteAll got %s", got)
	}

	// Simultaneous swap vs ordered sequential substitution.
	e := c.Add(x, c.Mul(c.Int(2), y))
	sim := c.SubstituteAll(e, map[Expr]Expr{x: y, y: x})
	ord := c.SubstituteOrdered(e, []Substitution{{Target: x, Replacement: y}, {Target: y, Replacement: x}})
	if !sim.Equal(c.Add(y, c.Mul(c.Int(2), x))) {
		t.Fatalf("simultaneous swap got %s", sim)
	}
	if !ord.Equal(c.Mul(c.Int(3), x)) {
		t.Fatalf("ordered substitution got %s, want 3*x", ord)
	}
}

func TestRuleRegistryPrioritiesTraceCyclesAndBudgets(t *testing.T) {
	c := New()
	x, y := c.Symbol("x"), c.Symbol("y")

	// Priority: higher priority rule wins.
	reg := NewRuleRegistry(
		Rule{
			Name:     "low",
			Priority: 1,
			Pattern:  Exact(x),
			Apply: func(c *Context, s *Scope, m Match, mode RewriteMode) (Expr, []Condition, bool) {
				return c.Int(1), nil, true
			},
		},
		Rule{
			Name:     "high",
			Priority: 10,
			Pattern:  Exact(x),
			Apply: func(c *Context, s *Scope, m Match, mode RewriteMode) (Expr, []Condition, bool) {
				return c.Int(2), nil, true
			},
		},
	)
	res, err := reg.Apply(c, x, RewriteOptions{Trace: true})
	if err != nil || !res.Converged || !res.Expr.Equal(c.Int(2)) || len(res.Trace) != 1 || res.Trace[0].Rule != "high" {
		t.Fatalf("priority/trace failed: %+v %v", res, err)
	}

	// Cycle detection: x -> y and y -> x.
	cycReg := NewRuleRegistry(
		Rule{
			Name:    "x_to_y",
			Pattern: Exact(x),
			Apply:   func(c *Context, s *Scope, m Match, mode RewriteMode) (Expr, []Condition, bool) { return y, nil, true },
		},
		Rule{
			Name:    "y_to_x",
			Pattern: Exact(y),
			Apply:   func(c *Context, s *Scope, m Match, mode RewriteMode) (Expr, []Condition, bool) { return x, nil, true },
		},
	)
	cycRes, err := cycReg.Apply(c, x, RewriteOptions{Trace: true})
	if err != nil || cycRes.Converged || !cycRes.CycleDetected || cycRes.Steps != 2 {
		t.Fatalf("cycle detection failed: %+v %v", cycRes, err)
	}

	// MaxSteps convergence limit: x -> f(x).
	growReg := NewRuleRegistry(Rule{
		Name:    "grow",
		Pattern: Exact(x),
		Apply: func(c *Context, s *Scope, m Match, mode RewriteMode) (Expr, []Condition, bool) {
			return c.Call("f", x), nil, true
		},
	})
	growRes, err := growReg.Apply(c, x, RewriteOptions{MaxSteps: 3})
	if err != nil || growRes.Converged || growRes.CycleDetected || growRes.Steps != 3 {
		t.Fatalf("MaxSteps guard failed: %+v %v", growRes, err)
	}

	// Cancellation respected.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := reg.ApplyContext(ctx, c, nil, x, RewriteOptions{}); !errors.Is(err, ErrCanceled) {
		t.Fatalf("expected ErrCanceled, got %v", err)
	}
}

func TestIdentityRulesPositiveAndNegative(t *testing.T) {
	c := New()
	reg := IdentityRules()

	// Positive cases with assumptions.
	a, _ := c.SymbolWith("a", Is(PropPositive))
	b, _ := c.SymbolWith("b", Is(PropPositive))
	n, _ := c.SymbolWith("n", Is(PropReal))
	u := c.Symbol("u")

	resPow, err := reg.Apply(c, c.Pow(c.Pow(a, n), c.Int(3)), RewriteOptions{})
	if err != nil || !resPow.Expr.Equal(c.Pow(a, c.Mul(c.Int(3), n))) {
		t.Fatalf("power_of_power positive failed: %+v %v", resPow, err)
	}

	resLogSum, err := reg.Apply(c, c.Add(c.Call("log", a), c.Call("log", b)), RewriteOptions{})
	if err != nil || !resLogSum.Expr.Equal(c.Call("log", c.Mul(a, b))) {
		t.Fatalf("log_sum_to_product positive failed: %+v %v", resLogSum, err)
	}

	resLogPow, err := reg.Apply(c, c.Call("log", c.Pow(a, n)), RewriteOptions{})
	if err != nil || !resLogPow.Expr.Equal(c.Mul(n, c.Call("log", a))) {
		t.Fatalf("log_power positive failed: %+v %v", resLogPow, err)
	}

	resTrig, err := reg.Apply(c, c.MustParse("sin(u)^2 + cos(u)^2 + sin(-u) + cos(-u)"), RewriteOptions{})
	if err != nil || !resTrig.Expr.Equal(c.MustParse("1 - sin(u) + cos(u)")) {
		t.Fatalf("trig rules positive failed: %+v %v", resTrig, err)
	}

	resTan, err := reg.Apply(c, c.Div(c.Call("sin", u), c.Call("cos", u)), RewriteOptions{})
	if err != nil || !resTan.Expr.Equal(c.Call("tan", u)) {
		t.Fatalf("sin_over_cos failed: %+v %v", resTan, err)
	}

	// Negative cases: preconditions NOT met must NOT rewrite!
	negBase := c.Symbol("negBase")
	negPow := c.Pow(c.Pow(negBase, c.Int(2)), c.Rat(big.NewRat(1, 2)))
	if res, err := reg.Apply(c, negPow, RewriteOptions{}); err != nil || !res.Expr.Equal(negPow) {
		t.Fatalf("power_of_power fired without precondition: %s", res.Expr)
	}
	negLogSum := c.Add(c.Call("log", u), c.Call("log", negBase))
	if res, err := reg.Apply(c, negLogSum, RewriteOptions{}); err != nil || !res.Expr.Equal(negLogSum) {
		t.Fatalf("log_sum_to_product fired without PropPositive: %s", res.Expr)
	}
	negLogPow := c.Call("log", c.Pow(u, n))
	if res, err := reg.Apply(c, negLogPow, RewriteOptions{}); err != nil || !res.Expr.Equal(negLogPow) {
		t.Fatalf("log_power fired without PropPositive: %s", res.Expr)
	}
}

func TestAlgebraOperationsAndUnsupportedErrors(t *testing.T) {
	c := New()
	x := c.Symbol("x")

	// Collect.
	collected := c.Collect(c.MustParse("a*x^2 + b*x^2 + c*x + d*x + 1"), x)
	if !collected.Equal(c.MustParse("1 + (c + d)*x + (a + b)*x^2")) {
		t.Fatalf("Collect got %s", collected)
	}

	// CombineFractions.
	comb := c.CombineFractions(c.MustParse("1/x + 1/x^2"), ModeStrict)
	if !comb.Expr.Equal(c.MustParse("(1 + x)/x^2")) {
		t.Fatalf("CombineFractions got %s", comb.Expr)
	}

	// Cancel with assumptions and strict mode conditions.
	ratExpr := c.MustParse("(x^2 - 1)/(x - 1)")
	cancStrict := c.Cancel(ratExpr, ModeStrict)
	if !cancStrict.Expr.Equal(c.MustParse("x + 1")) || len(cancStrict.Conditions) != 1 || cancStrict.Conditions[0].Kind != CondNonzero {
		t.Fatalf("Cancel strict got %+v", cancStrict)
	}
	cancFormal := c.Cancel(ratExpr, ModeFormal)
	if !cancFormal.Expr.Equal(c.MustParse("x + 1")) || !cancFormal.Unconditional() {
		t.Fatalf("Cancel formal got %+v", cancFormal)
	}

	// RationalizeDenominator positive cases.
	r1, err := c.RationalizeDenominator(c.MustParse("1/sqrt(2)"))
	if err != nil || !r1.Equal(c.MustParse("sqrt(2)/2")) {
		t.Fatalf("Rationalize 1/sqrt(2) got %s %v", r1, err)
	}
	r2, err := c.RationalizeDenominator(c.MustParse("1/(1 + sqrt(2))"))
	if err != nil {
		t.Fatal(err)
	}
	v2, err := c.EvalFloat(r2, nil)
	if err != nil || math.Abs(v2-(math.Sqrt(2)-1)) > 1e-14 {
		t.Fatalf("Rationalize 1/(1+sqrt(2)) = %s (val=%v, err=%v)", r2, v2, err)
	}

	// Unsupported radical denominators MUST return ErrUnsupported, never claim success.
	for _, s := range []string{"1/(1 + x^(1/3))", "1/(sqrt(2) + sqrt(3) + sqrt(5))", "x^(-1/3)"} {
		if _, err := c.RationalizeDenominator(c.MustParse(s)); !errors.Is(err, ErrUnsupported) {
			t.Fatalf("expected ErrUnsupported for RationalizeDenominator(%s), got %v", s, err)
		}
	}
}

// TestPropertyAlgebraIdentities10k validates 10,000 deterministic generated
// algebraic identities across Collect, CombineFractions, Cancel,
// RationalizeDenominator, and IdentityRules.
func TestPropertyAlgebraIdentities10k(t *testing.T) {
	const total = 10000
	rng := rand.New(rand.NewSource(20260004))
	c := New()
	reg := IdentityRules()

	for i := 0; i < total; i++ {
		if i%1000 == 0 {
			c = New()
		}
		x := c.Symbol("x")
		switch i % 5 {
		case 0: // Collect preserves exact polynomial value.
			a, b, d, e := int64(rng.Intn(11)-5), int64(rng.Intn(11)-5), int64(rng.Intn(11)-5), int64(rng.Intn(11)-5)
			y := c.Symbol("y")
			expr := c.Add(
				c.Mul(c.Int(a), y, c.Pow(x, c.Int(2))),
				c.Mul(c.Int(b), c.Pow(x, c.Int(2))),
				c.Mul(c.Int(d), y, x),
				c.Mul(c.Int(e), x),
				c.Int(3),
			)
			col := c.Collect(expr, x)
			vals := map[Expr]Expr{x: c.Int(int64(rng.Intn(7) - 3)), y: c.Int(int64(rng.Intn(7) - 3))}
			v1, err1 := c.EvalExact(expr, vals)
			v2, err2 := c.EvalExact(col, vals)
			if err1 != nil || err2 != nil || v1.Cmp(v2) != 0 {
				t.Fatalf("case %d Collect mismatch: %s vs %s (%v, %v)", i, v1, v2, err1, err2)
			}

		case 1: // CombineFractions preserves exact rational value at non-singular point.
			a := int64(rng.Intn(9) - 4)
			b := int64(rng.Intn(9) - 4)
			p := int64(rng.Intn(5) + 1)
			q := int64(rng.Intn(5) + 1)
			expr := c.Add(c.Div(c.Int(a), c.Add(x, c.Int(p))), c.Div(c.Int(b), c.Add(x, c.Int(q))))
			comb := c.CombineFractions(expr, ModeStrict)
			xv := c.Int(int64(rng.Intn(7) + 1)) // strictly positive, avoids -p, -q
			v1, err1 := c.EvalExact(expr, map[Expr]Expr{x: xv})
			v2, err2 := c.EvalExact(comb.Expr, map[Expr]Expr{x: xv})
			if err1 != nil || err2 != nil || v1.Cmp(v2) != 0 {
				t.Fatalf("case %d CombineFractions mismatch: %s vs %s (%v, %v)", i, v1, v2, err1, err2)
			}

		case 2: // Cancel on (x - r)(x - s) / (x - r) yields (x - s) with condition x - r != 0.
			r := int64(rng.Intn(11) - 5)
			s := int64(rng.Intn(11) - 5)
			num, err := c.Expand(c.Mul(c.Sub(x, c.Int(r)), c.Sub(x, c.Int(s))), 200)
			if err != nil {
				t.Fatal(err)
			}
			den := c.Sub(x, c.Int(r))
			res := c.Cancel(c.Div(num, den), ModeStrict)
			want := c.Sub(x, c.Int(s))
			if !res.Expr.Equal(want) {
				t.Fatalf("case %d Cancel got %s, want %s", i, res.Expr, want)
			}
			if res.Unconditional() {
				t.Fatalf("case %d Cancel in ModeStrict dropped nonzero condition", i)
			}

		case 3: // RationalizeDenominator on k / (u + sqrt(m)) matches float64 value.
			k := int64(rng.Intn(9) + 1)
			u := int64(rng.Intn(7) + 2)
			m := int64(rng.Intn(7) + 2)
			if u*u == m {
				m++
			}
			expr := c.Div(c.Int(k), c.Add(c.Int(u), c.Call("sqrt", c.Int(m))))
			rat, err := c.RationalizeDenominator(expr)
			if err != nil {
				t.Fatalf("case %d RationalizeDenominator failed: %v", i, err)
			}
			v1, err1 := c.EvalFloat(expr, nil)
			v2, err2 := c.EvalFloat(rat, nil)
			if err1 != nil || err2 != nil || math.Abs(v1-v2) > 1e-12 {
				t.Fatalf("case %d RationalizeDenominator mismatch: %v vs %v (%v, %v)", i, v1, v2, err1, err2)
			}

		case 4: // IdentityRules (Pythagorean + log rules with positive symbols).
			p, _ := c.SymbolWith("p", Is(PropPositive))
			q, _ := c.SymbolWith("q", Is(PropPositive))
			k := int64(rng.Intn(5) + 1)
			expr := c.Add(
				c.Pow(c.Call("sin", x), c.Int(2)),
				c.Pow(c.Call("cos", x), c.Int(2)),
				c.Call("log", c.Pow(p, c.Int(k))),
				c.Call("log", q),
			)
			res, err := reg.Apply(c, expr, RewriteOptions{})
			if err != nil || !res.Converged {
				t.Fatalf("case %d IdentityRules failed: %+v %v", i, res, err)
			}
			vals := map[string]float64{
				"x": float64(rng.Intn(10)+1) * 0.3,
				"p": float64(rng.Intn(5) + 2),
				"q": float64(rng.Intn(5) + 2),
			}
			v1, err1 := c.EvalFloat(expr, vals)
			v2, err2 := c.EvalFloat(res.Expr, vals)
			if err1 != nil || err2 != nil || math.Abs(v1-v2) > 1e-11 {
				t.Fatalf("case %d IdentityRules numeric mismatch: %v vs %v (%v, %v)", i, v1, v2, err1, err2)
			}
		}
	}
}
