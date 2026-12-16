package gosym

import (
	"bytes"
	"context"
	"errors"
	"math/big"
	"math/rand"
	"sync"
	"testing"
)

func genExpr(c *Context, r *rand.Rand, depth int) Expr {
	syms := []string{"x", "y", "z", "a", "b"}
	funcs := []string{"sin", "cos", "exp", "log", "f", "g"}
	if depth <= 0 {
		switch r.Intn(4) {
		case 0:
			return c.Int(int64(r.Intn(11) - 5))
		case 1:
			num := int64(r.Intn(11) - 5)
			den := int64(r.Intn(5) + 1)
			return c.Rat(big.NewRat(num, den))
		case 2:
			return c.Symbol(syms[r.Intn(len(syms))])
		default:
			return c.Symbol(syms[r.Intn(3)])
		}
	}
	switch r.Intn(6) {
	case 0:
		return genExpr(c, r, 0)
	case 1:
		n := 2 + r.Intn(3)
		args := make([]Expr, n)
		for i := range args {
			args[i] = genExpr(c, r, depth-1)
		}
		return c.Add(args...)
	case 2:
		n := 2 + r.Intn(3)
		args := make([]Expr, n)
		for i := range args {
			args[i] = genExpr(c, r, depth-1)
		}
		return c.Mul(args...)
	case 3:
		base := genExpr(c, r, depth-1)
		exp := c.Int(int64(r.Intn(5) - 2))
		return c.Pow(base, exp)
	case 4:
		fn := funcs[r.Intn(len(funcs))]
		if fn == "g" {
			return c.Call(fn, genExpr(c, r, depth-1), genExpr(c, r, depth-1))
		}
		return c.Call(fn, genExpr(c, r, depth-1))
	default:
		if r.Intn(20) == 0 {
			return c.Undefined()
		}
		return c.Sub(genExpr(c, r, depth-1), genExpr(c, r, depth-1))
	}
}

// TestPropertyRoundTrip10k verifies 10,000 deterministic generated round-trips
// across text Parse(String()), DAG JSON MarshalDAG/UnmarshalDAG, and Import.
func TestPropertyRoundTrip10k(t *testing.T) {
	const total = 10000
	rng := rand.New(rand.NewSource(20260002))
	c1 := New()
	c2 := New()

	for i := 0; i < total; i++ {
		if i%500 == 0 {
			c1 = New()
			c2 = New()
		}
		e := genExpr(c1, rng, 3)
		text := e.String()
		if len(text) <= MaxInputBytes {
			parsed, err := c1.Parse(text)
			if err != nil {
				t.Fatalf("case %d: Parse(%q) failed: %v", i, text, err)
			}
			if !parsed.Equal(e) {
				t.Fatalf("case %d: text round-trip mismatch: %q -> %q", i, text, parsed.String())
			}
		}

		dagBytes, err := c1.MarshalDAG(e)
		if err != nil {
			t.Fatalf("case %d: MarshalDAG failed: %v", i, err)
		}
		fromJSON, err := c2.UnmarshalDAG(dagBytes)
		if err != nil {
			t.Fatalf("case %d: UnmarshalDAG failed: %v", i, err)
		}
		fromImport, err := c2.Import(e)
		if err != nil {
			t.Fatalf("case %d: Import failed: %v", i, err)
		}
		if !fromJSON.Equal(fromImport) {
			t.Fatalf("case %d: UnmarshalDAG != Import: %q vs %q", i, fromJSON, fromImport)
		}
		if fromJSON.String() != text {
			t.Fatalf("case %d: cross-context text mismatch: %q vs %q", i, fromJSON, text)
		}
		fp1, err := c1.Fingerprint(e)
		if err != nil {
			t.Fatalf("case %d: Fingerprint c1 failed: %v", i, err)
		}
		fp2, err := c2.Fingerprint(fromJSON)
		if err != nil {
			t.Fatalf("case %d: Fingerprint c2 failed: %v", i, err)
		}
		if fp1 != fp2 {
			t.Fatalf("case %d: fingerprint mismatch: %s != %s", i, fp1, fp2)
		}
	}
}

func TestPropertyOwnership(t *testing.T) {
	c1, c2 := New(), New()
	x1 := c1.Symbol("x")
	x2 := c2.Symbol("x")
	p1, _ := c1.AsPolynomial(c1.MustParse("x + 1"), x1)

	mustMismatch := func(name string, fn func()) {
		t.Helper()
		var rec any
		func() {
			defer func() { rec = recover() }()
			fn()
		}()
		err, ok := rec.(error)
		if !ok || !errors.Is(err, ErrContextMismatch) {
			t.Fatalf("%s: expected ErrContextMismatch panic, got %#v", name, rec)
		}
	}

	mustMismatch("Add foreign", func() { c1.Add(x1, x2) })
	mustMismatch("Mul foreign", func() { c1.Mul(x1, x2) })
	mustMismatch("Pow foreign", func() { c1.Pow(x1, x2) })
	mustMismatch("Call foreign", func() { c1.Call("f", x2) })
	mustMismatch("Diff foreign", func() { _, _ = c1.Diff(x2, x1) })
	mustMismatch("Substitute foreign expr", func() { c1.Substitute(x2, nil) })
	mustMismatch("Substitute foreign val", func() { c1.Substitute(x1, map[Expr]Expr{x1: x2}) })
	mustMismatch("FreeSymbols foreign", func() { c1.FreeSymbols(x2) })
	mustMismatch("EvalFloat foreign", func() { _, _ = c1.EvalFloat(x2, nil) })
	mustMismatch("Expand foreign", func() { _, _ = c1.Expand(x2, 10) })
	mustMismatch("AsPolynomial foreign", func() { _, _ = c1.AsPolynomial(x2, x1) })
	mustMismatch("Polynomial.Expr foreign", func() { p1.Expr(c1, x2) })
	mustMismatch("MarshalDAG foreign", func() { _, _ = c1.MarshalDAG(x2) })
	mustMismatch("Fingerprint foreign", func() { _, _ = c1.Fingerprint(x2) })
	mustMismatch("zero Expr", func() { c1.Add(Expr{}, x1) })
}

func TestPropertyImmutability(t *testing.T) {
	c := New()
	x := c.Symbol("x")
	e := c.MustParse("3/5*x^2 + 7/11")

	args := e.Args()
	args[0] = c.Int(999)
	if e.String() != "7/11 + 3/5*x^2" {
		t.Fatalf("Args mutation affected expression: %s", e)
	}

	syms := c.FreeSymbols(e)
	syms[0] = c.Symbol("z")
	if got := c.FreeSymbols(e); len(got) != 1 || got[0].Name() != "x" {
		t.Fatalf("FreeSymbols mutation affected result: %v", got)
	}

	dag1, err := c.MarshalDAG(e)
	if err != nil {
		t.Fatal(err)
	}
	dagCopy := append([]byte(nil), dag1...)
	dag1[0] = 'X'
	dag2, err := c.MarshalDAG(e)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(dag2, dagCopy) {
		t.Fatal("MarshalDAG output was aliased")
	}

	p, err := c.AsPolynomial(e, x)
	if err != nil {
		t.Fatal(err)
	}
	c0 := p.Coeff(0)
	c0.SetInt64(999)
	if p.Coeff(0).RatString() != "7/11" {
		t.Fatalf("Polynomial.Coeff mutation affected polynomial: %s", p.Coeff(0).RatString())
	}
}

func TestPropertyDeterministicOrdering(t *testing.T) {
	rng := rand.New(rand.NewSource(777))
	terms := []string{"a", "b", "x^2", "sin(y)", "cos(x+y)", "3/4*z", "f(a, b)", "g(x)"}

	refCtx := New()
	refExprs := make([]Expr, len(terms))
	for i, s := range terms {
		refExprs[i] = refCtx.MustParse(s)
	}
	refSum := refCtx.Add(refExprs...)
	refProd := refCtx.Mul(refExprs...)
	refSumJSON, _ := refCtx.MarshalDAG(refSum)
	refProdJSON, _ := refCtx.MarshalDAG(refProd)
	refSumFP, _ := refCtx.Fingerprint(refSum)
	refProdFP, _ := refCtx.Fingerprint(refProd)

	for trial := 0; trial < 200; trial++ {
		c := New()
		perm := rng.Perm(len(terms))
		es := make([]Expr, len(terms))
		for i, idx := range perm {
			es[i] = c.MustParse(terms[idx])
		}
		sum := c.Add(es...)
		prod := c.Mul(es...)
		if sum.String() != refSum.String() || prod.String() != refProd.String() {
			t.Fatalf("trial %d: text order depended on permutation", trial)
		}
		sj, _ := c.MarshalDAG(sum)
		pj, _ := c.MarshalDAG(prod)
		if !bytes.Equal(sj, refSumJSON) || !bytes.Equal(pj, refProdJSON) {
			t.Fatalf("trial %d: DAG JSON depended on permutation", trial)
		}
		sfp, _ := c.Fingerprint(sum)
		pfp, _ := c.Fingerprint(prod)
		if sfp != refSumFP || pfp != refProdFP {
			t.Fatalf("trial %d: fingerprint depended on permutation", trial)
		}
	}
}

func TestPropertyConcurrency(t *testing.T) {
	shared := New()
	seedExpr := shared.MustParse("sin(x + y) + (x + 1)^3 + 2/3*z")
	seedFP, err := shared.Fingerprint(seedExpr)
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for g := 0; g < 16; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			local := New()
			for i := 0; i < 50; i++ {
				e, err := shared.ParseWithOptions("2/3z + (1+x)^3 + sin(y+x)", ParseOptions{ImplicitMul: true})
				if err != nil || !e.Equal(seedExpr) {
					t.Errorf("goroutine %d: parse mismatch: %v %v", id, e, err)
					return
				}
				_ = e.String()
				if _, err := shared.DiffContext(context.Background(), e, shared.Symbol("x"), Budget{MaxWork: 200}); err != nil {
					t.Errorf("goroutine %d: diff failed: %v", id, err)
					return
				}
				if _, err := shared.ExpandContext(context.Background(), e, Budget{MaxWork: 500}); err != nil {
					t.Errorf("goroutine %d: expand failed: %v", id, err)
					return
				}
				data, err := shared.MarshalDAG(e)
				if err != nil {
					t.Errorf("goroutine %d: marshal failed: %v", id, err)
					return
				}
				imp, err := local.Import(e)
				if err != nil {
					t.Errorf("goroutine %d: import failed: %v", id, err)
					return
				}
				unm, err := local.UnmarshalDAG(data)
				if err != nil || !unm.Equal(imp) {
					t.Errorf("goroutine %d: unmarshal/import mismatch: %v", id, err)
					return
				}
				fp, err := local.Fingerprint(imp)
				if err != nil || fp != seedFP {
					t.Errorf("goroutine %d: fingerprint mismatch: %s != %s (%v)", id, fp, seedFP, err)
					return
				}
			}
		}(g)
	}
	wg.Wait()
}
