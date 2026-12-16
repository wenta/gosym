package gosym

import (
	"errors"
	"math"
	"math/big"
	"testing"
)

func TestExactIntegerAndRationalSpecialization(t *testing.T) {
	c := New()
	a := c.Int(6)
	b := c.Rat(big.NewRat(12, 2))
	if !a.Equal(b) {
		t.Fatalf("expected canonical equality between Int(6) and Rat(12/2): %s vs %s", a, b)
	}
	if !a.IsInteger() {
		t.Fatal("Int(6) must report IsInteger() == true")
	}
	v, ok := a.Int64()
	if !ok || v != 6 {
		t.Fatalf("Int64() = (%d, %v), want (6, true)", v, ok)
	}
	bi, ok := a.BigInt()
	if !ok || bi.Cmp(big.NewInt(6)) != 0 {
		t.Fatalf("BigInt() = (%v, %v), want (6, true)", bi, ok)
	}
	// Mutating returned BigInt must not mutate the interned node.
	bi.SetInt64(999)
	if v2, _ := a.Int64(); v2 != 6 {
		t.Fatalf("BigInt mutation leaked into node: got %d", v2)
	}

	frac := c.Rat(big.NewRat(3, 4))
	if frac.IsInteger() {
		t.Fatal("Rat(3/4) must report IsInteger() == false")
	}
	if _, ok := frac.BigInt(); ok {
		t.Fatal("Rat(3/4).BigInt() should be false")
	}

	huge := new(big.Int).Lsh(big.NewInt(1), 100)
	hExpr := c.BigInt(huge)
	huge.SetInt64(0)
	if !hExpr.IsInteger() {
		t.Fatal("BigInt should be integer")
	}
	if _, ok := hExpr.Int64(); ok {
		t.Fatal("2^100 should not fit in int64")
	}
	gotBig, ok := hExpr.BigInt()
	if !ok || gotBig.BitLen() != 101 {
		t.Fatalf("unexpected huge BigInt: %v %v", gotBig, ok)
	}
}

func TestSymbolicConstantsAndImaginaryUnit(t *testing.T) {
	c := New()
	cases := [][2]string{
		{"I^0", "1"},
		{"I^1", "I"},
		{"I^2", "-1"},
		{"I^3", "-I"},
		{"I^4", "1"},
		{"I^(-1)", "-I"},
		{"I^101", "I"},
		{"I*I", "-1"},
		{"2*I*3*I", "-6"},
		{"sin(pi)", "0"},
		{"cos(pi)", "-1"},
		{"tan(pi)", "0"},
		{"log(E)", "1"},
		{"abs(I)", "1"},
		{"abs(pi)", "pi"},
		{"abs(E)", "E"},
	}
	for _, tc := range cases {
		got := c.MustParse(tc[0])
		want := c.MustParse(tc[1])
		if !got.Equal(want) {
			t.Errorf("%s = %s, want %s", tc[0], got, want)
		}
	}

	x := c.Symbol("x")
	for _, k := range []Expr{c.Pi(), c.E(), c.I()} {
		d, err := c.Diff(k, x)
		if err != nil || !d.Equal(c.Int(0)) {
			t.Fatalf("Diff(%s, x) = (%s, %v), want 0", k, d, err)
		}
	}

	vPi, err := c.EvalFloat(c.Pi(), nil)
	if err != nil || math.Abs(vPi-math.Pi) > 1e-15 {
		t.Fatalf("EvalFloat(pi) = (%v, %v)", vPi, err)
	}
	vE, err := c.EvalFloat(c.E(), nil)
	if err != nil || math.Abs(vE-math.E) > 1e-15 {
		t.Fatalf("EvalFloat(E) = (%v, %v)", vE, err)
	}
	if _, err := c.EvalFloat(c.I(), nil); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("expected ErrUnsupported for EvalFloat(I), got %v", err)
	}
}

func TestInfinityAndNaNSemantics(t *testing.T) {
	c := New()
	cases := [][2]string{
		{"oo + oo", "oo"},
		{"-oo + (-oo)", "-oo"},
		{"oo - oo", "undefined"},
		{"oo + 5", "oo"},
		{"oo + pi", "oo"},
		{"-oo + 5", "-oo"},
		{"zoo + 5", "zoo"},
		{"zoo + zoo", "undefined"},
		{"zoo + oo", "undefined"},
		{"0 * oo", "undefined"},
		{"0 * (-oo)", "undefined"},
		{"0 * zoo", "undefined"},
		{"2 * oo", "oo"},
		{"(-2) * oo", "-oo"},
		{"(-1) * (-oo)", "oo"},
		{"oo * oo", "oo"},
		{"oo * (-oo)", "-oo"},
		{"(-oo) * (-oo)", "oo"},
		{"oo * zoo", "zoo"},
		{"2 * zoo", "zoo"},
		{"oo^0", "undefined"},
		{"(-oo)^0", "undefined"},
		{"zoo^0", "undefined"},
		{"1^oo", "undefined"},
		{"1^(-oo)", "undefined"},
		{"1^zoo", "undefined"},
		{"0^oo", "0"},
		{"0^(-oo)", "undefined"},
		{"oo^3", "oo"},
		{"oo^(-2)", "0"},
		{"(-oo)^2", "oo"},
		{"(-oo)^3", "-oo"},
		{"2^oo", "oo"},
		{"(1/2)^oo", "0"},
		{"2^(-oo)", "0"},
		{"(1/2)^(-oo)", "oo"},
		{"(-2)^oo", "undefined"},
		{"exp(oo)", "oo"},
		{"exp(-oo)", "0"},
		{"log(oo)", "oo"},
		{"sin(oo)", "undefined"},
		{"cos(oo)", "undefined"},
		{"abs(-oo)", "oo"},
		{"abs(zoo)", "oo"},
		{"nan", "undefined"},
	}
	for _, tc := range cases {
		got := c.MustParse(tc[0])
		want := c.MustParse(tc[1])
		if !got.Equal(want) {
			t.Errorf("%s = %s, want %s", tc[0], got, want)
		}
	}

	// oo + x with unknown finiteness of x must NOT silently drop x.
	if got := c.MustParse("oo + x"); got.Equal(c.Infinity()) {
		t.Fatalf("oo + x silently collapsed to oo without finiteness assumption")
	}

	x := c.Symbol("x")
	for _, inf := range []Expr{c.Infinity(), c.NegInfinity(), c.ComplexInfinity()} {
		if _, err := c.Diff(inf, x); !errors.Is(err, ErrUndefined) {
			t.Fatalf("Diff(%s, x) expected ErrUndefined, got %v", inf, err)
		}
		if _, err := c.EvalFloat(inf, nil); !errors.Is(err, ErrUndefined) {
			t.Fatalf("EvalFloat(%s) expected ErrUndefined, got %v", inf, err)
		}
	}

	// Round-trip via text, DAG JSON, and Import.
	expr := c.MustParse("pi*x + E^x + I*y + oo*z")
	if parsed := c.MustParse(expr.String()); !parsed.Equal(expr) {
		t.Fatalf("text round-trip mismatch: %s -> %s", expr, parsed)
	}
	dag, err := c.MarshalDAG(expr)
	if err != nil {
		t.Fatal(err)
	}
	c2 := New()
	unm, err := c2.UnmarshalDAG(dag)
	if err != nil {
		t.Fatal(err)
	}
	imp, err := c2.Import(expr)
	if err != nil {
		t.Fatal(err)
	}
	if !unm.Equal(imp) || unm.String() != expr.String() {
		t.Fatalf("interchange mismatch: %s vs %s vs %s", unm, imp, expr)
	}
}
