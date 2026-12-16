package gosym

import "testing"

// TestSingularityAndBranchCorpus validates curated singularity, cancellation,
// and principal-branch test cases in ModeStrict and ModeFormal.
func TestSingularityAndBranchCorpus(t *testing.T) {
	t.Run("x/x strict mode requires nonzero condition", func(t *testing.T) {
		c := New()
		x := c.Symbol("x")
		expr := c.Div(x, x)

		// Kernel construction itself must not drop x/x -> 1.
		if expr.Equal(c.Int(1)) {
			t.Fatal("kernel silently simplified x/x to 1")
		}

		// ModeStrict without assumptions must attach x != 0.
		res := c.Simplify(expr, ModeStrict)
		if !res.Expr.Equal(c.Int(1)) {
			t.Fatalf("got %s, want 1", res.Expr)
		}
		if res.Unconditional() || len(res.Conditions) != 1 || res.Conditions[0].Kind != CondNonzero || !res.Conditions[0].Expr.Equal(x) {
			t.Fatalf("strict x/x must require condition x != 0, got %+v", res.Conditions)
		}

		// With scoped nonzero assumption, cancellation is unconditional.
		sc, err := c.WithAssumptions(x, Is(PropNonzero))
		if err != nil {
			t.Fatal(err)
		}
		resNZ := sc.Simplify(expr, ModeStrict)
		if !resNZ.Expr.Equal(c.Int(1)) || !resNZ.Unconditional() {
			t.Fatalf("expected unconditional 1 for nonzero x, got %+v", resNZ)
		}

		// With scoped zero assumption, x/x is undefined (0/0).
		scZero, err := c.WithAssumptions(x, Is(PropZero))
		if err != nil {
			t.Fatal(err)
		}
		resZ := scZero.Simplify(expr, ModeStrict)
		if resZ.Expr.Kind() != Undefined {
			t.Fatalf("expected Undefined for 0/0, got %s", resZ.Expr)
		}

		// ModeFormal cancels unknown x/x without condition, but still rejects known 0/0.
		resFormal := c.Simplify(expr, ModeFormal)
		if !resFormal.Expr.Equal(c.Int(1)) || !resFormal.Unconditional() {
			t.Fatalf("expected unconditional 1 in ModeFormal, got %+v", resFormal)
		}
		if resFormalZero := scZero.Simplify(expr, ModeFormal); resFormalZero.Expr.Kind() != Undefined {
			t.Fatalf("ModeFormal must not simplify known 0/0, got %s", resFormalZero.Expr)
		}
	})

	t.Run("pole-preserving combination is unconditional", func(t *testing.T) {
		c := New()
		x := c.Symbol("x")
		expr := c.Mul(c.Pow(x, c.Int(-1)), c.Pow(x, c.Int(-2)))
		res := c.Simplify(expr, ModeStrict)
		if !res.Expr.Equal(c.Pow(x, c.Int(-3))) || !res.Unconditional() {
			t.Fatalf("got %+v, want unconditional x^(-3)", res)
		}
	})

	t.Run("sqrt(x^2) branch behavior across domains", func(t *testing.T) {
		c := New()
		x := c.Symbol("x")
		expr := c.Call("sqrt", c.Pow(x, c.Int(2)))

		// Unknown x (may be complex, e.g. x = I => sqrt(I^2) = I != abs(I) = 1):
		if res := c.Simplify(expr, ModeStrict); !res.Expr.Equal(expr) {
			t.Fatalf("unknown complex x must not simplify sqrt(x^2), got %s", res.Expr)
		}

		scReal, _ := c.WithAssumptions(x, Is(PropReal))
		if res := scReal.Simplify(expr, ModeStrict); !res.Expr.Equal(c.Call("abs", x)) || !res.Unconditional() {
			t.Fatalf("real x: sqrt(x^2) got %+v, want abs(x)", res)
		}

		scPos, _ := c.WithAssumptions(x, Is(PropPositive))
		if res := scPos.Simplify(expr, ModeStrict); !res.Expr.Equal(x) || !res.Unconditional() {
			t.Fatalf("positive x: sqrt(x^2) got %+v, want x", res)
		}

		scNeg, _ := c.WithAssumptions(x, Is(PropNegative))
		if res := scNeg.Simplify(expr, ModeStrict); !res.Expr.Equal(c.Neg(x)) || !res.Unconditional() {
			t.Fatalf("negative x: sqrt(x^2) got %+v, want -x", res)
		}

		scNonneg, _ := c.WithAssumptions(x, Is(PropReal), Not(PropNegative))
		if res := scNonneg.Simplify(expr, ModeStrict); !res.Expr.Equal(x) || !res.Unconditional() {
			t.Fatalf("nonnegative real x: sqrt(x^2) got %+v, want x", res)
		}
	})

	t.Run("log/exp branch cuts and singularities", func(t *testing.T) {
		c := New()
		x := c.Symbol("x")

		logExp := c.Call("log", c.Call("exp", x))
		if res := c.Simplify(logExp, ModeStrict); !res.Expr.Equal(logExp) {
			t.Fatalf("unknown x must not simplify log(exp(x)), got %s", res.Expr)
		}
		scReal, _ := c.WithAssumptions(x, Is(PropReal))
		if res := scReal.Simplify(logExp, ModeStrict); !res.Expr.Equal(x) || !res.Unconditional() {
			t.Fatalf("real x: log(exp(x)) got %+v, want x", res)
		}

		expLog := c.Call("exp", c.Call("log", x))
		resStrict := c.Simplify(expLog, ModeStrict)
		if !resStrict.Expr.Equal(x) || len(resStrict.Conditions) != 1 || resStrict.Conditions[0].Kind != CondNonzero {
			t.Fatalf("strict exp(log(x)) must require x != 0, got %+v", resStrict)
		}
		scPos, _ := c.WithAssumptions(x, Is(PropPositive))
		if res := scPos.Simplify(expLog, ModeStrict); !res.Expr.Equal(x) || !res.Unconditional() {
			t.Fatalf("positive x: exp(log(x)) got %+v, want unconditional x", res)
		}
		scZero, _ := c.WithAssumptions(x, Is(PropZero))
		if res := scZero.Simplify(expLog, ModeStrict); res.Expr.Kind() != Undefined {
			t.Fatalf("zero x: exp(log(x)) must be Undefined, got %s", res.Expr)
		}
	})

	t.Run("abs and sqrt product branch safety", func(t *testing.T) {
		c := New()
		x := c.Symbol("x")
		y := c.Symbol("y")

		// sqrt(x)*sqrt(y) must not merge to sqrt(x*y) for unknown x, y.
		prodSqrt := c.Mul(c.Call("sqrt", x), c.Call("sqrt", y))
		if res := c.Simplify(prodSqrt, ModeStrict); !res.Expr.Equal(prodSqrt) {
			t.Fatalf("sqrt(x)*sqrt(y) unexpectedly merged to %s", res.Expr)
		}

		scReal, _ := c.WithAssumptions(x, Is(PropReal))
		if res := scReal.Simplify(c.Pow(c.Call("abs", x), c.Int(2)), ModeStrict); !res.Expr.Equal(c.Pow(x, c.Int(2))) {
			t.Fatalf("real abs(x)^2 got %s, want x^2", res.Expr)
		}
		scNeg, _ := c.WithAssumptions(x, Is(PropNegative))
		if res := scNeg.Simplify(c.Call("abs", x), ModeStrict); !res.Expr.Equal(c.Neg(x)) {
			t.Fatalf("negative abs(x) got %s, want -x", res.Expr)
		}
	})
}
