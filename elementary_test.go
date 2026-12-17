package gosym

import (
	"errors"
	"math"
	"math/cmplx"
	"math/rand"
	"strings"
	"testing"
)

func TestComplexAwareElementaryFunctionsAndEvalComplex(t *testing.T) {
	c := New()
	exactCases := [][2]string{
		{"exp(I*pi)", "-1"},
		{"exp(2*I*pi)", "1"},
		{"exp(I*pi/2)", "I"},
		{"exp(-I*pi/2)", "-I"},
		{"sin(pi/2)", "1"},
		{"sin(-pi/2)", "-1"},
		{"cos(pi/2)", "0"},
		{"tan(pi/4)", "1"},
		{"tan(pi/2)", "undefined"},
		{"atan(1)", "pi/4"},
		{"asin(0)", "0"},
		{"acos(1)", "0"},
		{"sinh(0)", "0"},
		{"cosh(0)", "1"},
		{"tanh(0)", "0"},
		{"asinh(0)", "0"},
		{"acosh(1)", "0"},
		{"atanh(0)", "0"},
	}
	for _, tc := range exactCases {
		got := c.MustParse(tc[0])
		want := c.MustParse(tc[1])
		if !got.Equal(want) {
			t.Errorf("%s = %s, want %s", tc[0], got, want)
		}
	}

	v1, err := c.EvalComplex(c.MustParse("sqrt(-1)"), nil)
	if err != nil || cmplx.Abs(v1-1i) > 1e-14 {
		t.Fatalf("EvalComplex(sqrt(-1)) = (%v, %v)", v1, err)
	}
	v2, err := c.EvalComplex(c.MustParse("log(-1)"), nil)
	if err != nil || cmplx.Abs(v2-complex(0, math.Pi)) > 1e-14 {
		t.Fatalf("EvalComplex(log(-1)) = (%v, %v)", v2, err)
	}
	v3, err := c.EvalComplex(c.MustParse("exp(I*z) - (cos(z) + I*sin(z))"), map[string]complex128{"z": 1.3 + 0.7i})
	if err != nil || cmplx.Abs(v3) > 1e-13 {
		t.Fatalf("Euler identity residual = (%v, %v)", v3, err)
	}
}

func TestVariableExponentHigherDerivativeAndVectorCalculus(t *testing.T) {
	c := New()
	x, y := c.Symbol("x"), c.Symbol("y")

	// Variable exponent differentiation and strict domain condition.
	xx := c.Pow(x, x)
	dxx, err := c.Diff(xx, x)
	if err != nil {
		t.Fatal(err)
	}
	val, err := c.EvalFloat(dxx, map[string]float64{"x": 2})
	want := 4 * (1 + math.Log(2))
	if err != nil || math.Abs(val-want) > 1e-13 {
		t.Fatalf("Diff(x^x, x) at x=2: got %v, want %v (%v)", val, want, err)
	}

	dCond, err := c.DiffConditional(xx, x, ModeStrict)
	if err != nil || dCond.Unconditional() || dCond.Conditions[0].Kind != CondPositive {
		t.Fatalf("DiffConditional(x^x) expected CondPositive(x), got %+v %v", dCond, err)
	}
	scPos, _ := c.WithAssumptions(x, Is(PropPositive))
	dCondPos, err := scPos.DiffConditional(xx, x, ModeStrict)
	if err != nil || !dCondPos.Unconditional() {
		t.Fatalf("DiffConditional(x^x) with x>0 expected unconditional, got %+v %v", dCondPos, err)
	}

	// Explicit singularity: 0^x cannot be differentiated via log(0).
	if _, err := c.Diff(c.Pow(c.Int(0), x), x); !errors.Is(err, ErrUndefined) {
		t.Fatalf("expected ErrUndefined for Diff(0^x, x), got %v", err)
	}

	// Higher derivatives.
	d3, err := c.DiffN(c.MustParse("x^4"), x, 3)
	if err != nil || !d3.Equal(c.MustParse("24*x")) {
		t.Fatalf("DiffN(x^4, x, 3) = %s %v", d3, err)
	}

	// Unevaluated Derivative, DiffFormal, and EvaluateDerivatives.
	unEval := c.Derivative(c.Pow(x, c.Int(3)), x, 2)
	evaled, err := c.EvaluateDerivatives(unEval)
	if err != nil || !evaled.Equal(c.MustParse("6*x")) {
		t.Fatalf("EvaluateDerivatives got %s %v", evaled, err)
	}
	formal, err := c.DiffFormal(c.Add(c.Call("f", x), c.Pow(x, c.Int(2))), x)
	if err != nil || !formal.Equal(c.Add(c.Derivative(c.Call("f", x), x, 1), c.Mul(c.Int(2), x))) {
		t.Fatalf("DiffFormal got %s %v", formal, err)
	}

	// Inverse trig/hyperbolic derivatives verified numerically against finite differences.
	for _, fn := range []string{"tanh(x)", "asin(x)", "acos(x)", "atan(x)", "asinh(x)", "acosh(x)", "atanh(x)"} {
		e := c.MustParse(fn)
		d, err := c.Diff(e, x)
		if err != nil {
			t.Fatalf("Diff(%s) failed: %v", fn, err)
		}
		pt := 0.4
		if fn == "acosh(x)" {
			pt = 1.6
		}
		h := 1e-6
		fPlus, err1 := c.EvalFloat(e, map[string]float64{"x": pt + h})
		fMinus, err2 := c.EvalFloat(e, map[string]float64{"x": pt - h})
		dVal, err3 := c.EvalFloat(d, map[string]float64{"x": pt})
		if err1 != nil || err2 != nil || err3 != nil {
			t.Fatalf("%s eval err: %v %v %v", fn, err1, err2, err3)
		}
		numDeriv := (fPlus - fMinus) / (2 * h)
		if math.Abs(dVal-numDeriv) > 1e-7 {
			t.Fatalf("Diff(%s) at %v: symbolic=%v numeric=%v", fn, pt, dVal, numDeriv)
		}
	}

	// Gradient, Jacobian, Hessian.
	poly := c.MustParse("x^2*y + 3*y^2")
	grad, err := c.Gradient(poly, []Expr{x, y})
	if err != nil || !grad[0].Equal(c.MustParse("2*x*y")) || !grad[1].Equal(c.MustParse("x^2 + 6*y")) {
		t.Fatalf("Gradient got %v %v", grad, err)
	}
	hess, err := c.Hessian(poly, []Expr{x, y})
	if err != nil || !hess[0][1].Equal(hess[1][0]) || !hess[0][1].Equal(c.MustParse("2*x")) || !hess[1][1].Equal(c.Int(6)) {
		t.Fatalf("Hessian got %v %v", hess, err)
	}
	jac, err := c.Jacobian([]Expr{c.Mul(x, y), c.Add(x, c.Pow(y, c.Int(2)))}, []Expr{x, y})
	if err != nil || !jac[0][0].Equal(y) || !jac[1][1].Equal(c.Mul(c.Int(2), y)) {
		t.Fatalf("Jacobian got %v %v", jac, err)
	}
}

func TestElementaryAntidifferentiation(t *testing.T) {
	c := New()
	x := c.Symbol("x")

	cases := []struct {
		expr      string
		pt        float64
		wantConds int
	}{
		{"3*x^2 + 2*x + 5", 1.5, 0},
		{"(2*x + 1)^3", 1.2, 0},
		{"1/x", 2.0, 1},
		{"exp(3*x + 1)", 0.7, 0},
		{"sin(2*x - 1)", 0.8, 0},
		{"cos(4*x)", 0.5, 0},
		{"sinh(2*x)", 0.6, 0},
		{"cosh(3*x)", 0.4, 0},
		{"cos(x)^(-2)", 0.5, 1},
		{"1/(1 + (2*x + 1)^2)", 0.9, 0},
		{"log(x)", 2.5, 1},
		{"2^x", 1.3, 0},
	}

	for _, tc := range cases {
		e := c.MustParse(tc.expr)
		res, err := c.Integrate(e, x)
		if err != nil {
			t.Fatalf("Integrate(%s) failed: %v", tc.expr, err)
		}
		if len(res.Conditions) < tc.wantConds {
			t.Errorf("Integrate(%s) expected at least %d condition(s), got %+v", tc.expr, tc.wantConds, res.Conditions)
		}
		// Verify d/dx(F(x)) == f(x) at non-singular witness point.
		df, err := c.Diff(res.Expr, x)
		if err != nil {
			t.Fatalf("Diff(Integrate(%s)) failed: %v", tc.expr, err)
		}
		v1, err1 := c.EvalFloat(e, map[string]float64{"x": tc.pt})
		v2, err2 := c.EvalFloat(df, map[string]float64{"x": tc.pt})
		if err1 != nil || err2 != nil || math.Abs(v1-v2) > 1e-11 {
			t.Errorf("Integrate(%s) -> %s, d/dx=%s: %v vs %v (%v, %v)", tc.expr, res.Expr, df, v1, v2, err1, err2)
		}
	}

	// Unsupported integrands must return ErrUnsupported, never fabricated results.
	for _, s := range []string{"exp(x^2)", "sin(x)/x", "f(x)"} {
		if _, err := c.Integrate(c.MustParse(s), x); !errors.Is(err, ErrUnsupported) {
			t.Fatalf("expected ErrUnsupported for Integrate(%s), got %v", s, err)
		}
	}
}

func TestPrettyAndLaTeXPrinters(t *testing.T) {
	c := New()
	e := c.MustParse("x^2 - 3*x + pi/2 + sqrt(y)")
	pretty := e.Pretty()
	if !strings.Contains(pretty, "x²") || !strings.Contains(pretty, "π") || !strings.Contains(pretty, "√y") {
		t.Fatalf("unexpected Pretty output: %q", pretty)
	}
	latex := e.LaTeX()
	if !strings.Contains(latex, `x^{2}`) || !strings.Contains(latex, `\pi`) || !strings.Contains(latex, `\sqrt{y}`) {
		t.Fatalf("unexpected LaTeX output: %q", latex)
	}

	d := c.Derivative(c.Call("f", c.Symbol("x")), c.Symbol("x"), 2)
	if !strings.Contains(d.LaTeX(), `\frac{d^{2}}{dx^{2}}`) {
		t.Fatalf("unexpected Derivative LaTeX: %q", d.LaTeX())
	}
	if !strings.Contains(d.Pretty(), "d^2/dx^2") {
		t.Fatalf("unexpected Derivative Pretty: %q", d.Pretty())
	}
}

// TestPropertyElementaryCalculus10k runs 10,000 reproducible elementary
// differentiation and antidifferentiation checks verifying d/dx(Integrate(f)) == f
// and exact/numeric derivative identities.
func TestPropertyElementaryCalculus10k(t *testing.T) {
	const total = 10000
	rng := rand.New(rand.NewSource(20260100))
	c := New()

	for i := 0; i < total; i++ {
		if i%1000 == 0 {
			c = New()
		}
		x := c.Symbol("x")
		a := int64(rng.Intn(7) - 3)
		if a == 0 {
			a = 2
		}
		b := int64(rng.Intn(7) - 3)
		k := int64(rng.Intn(5) + 1)

		var f Expr
		pt := 1.2 + float64(rng.Intn(5))*0.15
		switch i % 4 {
		case 0: // Polynomial
			f = c.Add(c.Mul(c.Int(a), c.Pow(x, c.Int(k))), c.Mul(c.Int(b), x), c.Int(3))
		case 1: // Affine exp/trig
			u := c.Add(c.Mul(c.Int(a), x), c.Int(b))
			if i%8 == 1 {
				f = c.Call("exp", u)
			} else {
				f = c.Add(c.Call("sin", u), c.Call("cos", u))
			}
		case 2: // Affine hyperbolic
			u := c.Add(c.Mul(c.Int(a), x), c.Int(b))
			f = c.Add(c.Call("sinh", u), c.Mul(c.Int(k), c.Call("cosh", u)))
		case 3: // Rational 1/(1 + (a*x+b)^2) or 1/x
			if i%8 == 3 {
				f = c.Div(c.Int(a), x)
			} else {
				u := c.Add(c.Mul(c.Int(a), x), c.Int(b))
				f = c.Pow(c.Add(c.Int(1), c.Pow(u, c.Int(2))), c.Int(-1))
			}
		}

		integ, err := c.Integrate(f, x)
		if err != nil {
			t.Fatalf("case %d Integrate(%s) failed: %v", i, f, err)
		}
		df, err := c.Diff(integ.Expr, x)
		if err != nil {
			t.Fatalf("case %d Diff(Integrate(%s)) failed: %v", i, f, err)
		}
		v1, err1 := c.EvalFloat(f, map[string]float64{"x": pt})
		v2, err2 := c.EvalFloat(df, map[string]float64{"x": pt})
		if err1 != nil || err2 != nil {
			t.Fatalf("case %d eval failed: %v %v", i, err1, err2)
		}
		tol := 1e-9 * math.Max(1, math.Abs(v1))
		if math.Abs(v1-v2) > tol {
			t.Fatalf("case %d d/dx(Integrate(%s)) mismatch at %v: %v vs %v", i, f, pt, v1, v2)
		}
	}
}
