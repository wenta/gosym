package gosym

import (
	"errors"
	"testing"
)

func TestTriStateLogic(t *testing.T) {
	if True.Not() != False || False.Not() != True || Unknown.Not() != Unknown {
		t.Fatal("TriState.Not failed")
	}
	if True.And(True) != True || True.And(False) != False || Unknown.And(False) != False || True.And(Unknown) != Unknown {
		t.Fatal("TriState.And failed")
	}
	if False.Or(False) != False || False.Or(True) != True || Unknown.Or(True) != True || False.Or(Unknown) != Unknown {
		t.Fatal("TriState.Or failed")
	}
}

func TestAssumptionImplicationsAndConsistency(t *testing.T) {
	c := New()

	n, err := c.SymbolWith("n", Is(PropEven))
	if err != nil {
		t.Fatal(err)
	}
	wantEven := map[Property]TriState{
		PropEven:     True,
		PropOdd:      False,
		PropInteger:  True,
		PropRational: True,
		PropReal:     True,
		PropComplex:  True,
		PropFinite:   True,
		PropPositive: Unknown,
		PropZero:     Unknown,
	}
	for prop, want := range wantEven {
		if got := c.Ask(n, prop); got != want {
			t.Errorf("even symbol Ask(%s) = %s, want %s", prop, got, want)
		}
	}

	k, err := c.SymbolWith("k", Is(PropInteger), Not(PropEven))
	if err != nil {
		t.Fatal(err)
	}
	if c.Ask(k, PropOdd) != True || c.Ask(k, PropNonzero) != True || c.Ask(k, PropZero) != False {
		t.Fatalf("expected odd/nonzero closure for integer+!even, got odd=%s nonzero=%s zero=%s",
			c.Ask(k, PropOdd), c.Ask(k, PropNonzero), c.Ask(k, PropZero))
	}

	r, err := c.SymbolWith("r", Is(PropReal), Not(PropPositive), Is(PropNonzero))
	if err != nil {
		t.Fatal(err)
	}
	if c.Ask(r, PropNegative) != True {
		t.Fatalf("expected trichotomy closure negative=true, got %s", c.Ask(r, PropNegative))
	}

	z, err := c.SymbolWith("z", Is(PropReal), Not(PropPositive), Not(PropNegative))
	if err != nil {
		t.Fatal(err)
	}
	if c.Ask(z, PropZero) != True || c.Ask(z, PropEven) != True {
		t.Fatalf("expected zero/even closure, got zero=%s even=%s", c.Ask(z, PropZero), c.Ask(z, PropEven))
	}

	// Contrapositive: Not(Real) => !Rational, !Integer, !Positive, !Negative, !Zero.
	w, err := c.SymbolWith("w", Not(PropReal))
	if err != nil {
		t.Fatal(err)
	}
	for _, prop := range []Property{PropRational, PropInteger, PropPositive, PropNegative, PropZero, PropEven, PropOdd} {
		if got := c.Ask(w, prop); got != False {
			t.Errorf("Not(Real) contrapositive Ask(%s) = %s, want false", prop, got)
		}
	}

	// Inconsistent assumptions must fail cleanly without corrupting state.
	inconsistent := [][]Fact{
		{Is(PropPositive), Is(PropNegative)},
		{Is(PropEven), Is(PropOdd)},
		{Is(PropZero), Is(PropNonzero)},
		{Is(PropInteger), Not(PropReal)},
		{Is(PropPositive), Is(PropZero)},
		{Is(PropOdd), Is(PropZero)},
	}
	for i, facts := range inconsistent {
		sym := c.Symbol("bad")
		if err := c.Assume(sym, facts...); !errors.Is(err, ErrMalformed) {
			t.Errorf("case %d: expected ErrMalformed for inconsistent facts %+v, got %v", i, facts, err)
		}
		if c.Ask(sym, PropPositive) != Unknown {
			t.Errorf("case %d: failed Assume mutated symbol state", i)
		}
	}
}

func TestSignAndPropertyInference(t *testing.T) {
	c := New()
	p, _ := c.SymbolWith("p", Is(PropPositive))
	q, _ := c.SymbolWith("q", Is(PropNegative))
	e, _ := c.SymbolWith("e", Is(PropEven))
	o, _ := c.SymbolWith("o", Is(PropOdd))
	r, _ := c.SymbolWith("r", Is(PropReal))

	if c.Ask(c.Add(p, c.Pi()), PropPositive) != True {
		t.Error("p + pi should be positive")
	}
	if c.Ask(c.Mul(q, q), PropPositive) != True {
		t.Error("q^2 (q < 0) should be positive")
	}
	if c.Ask(c.Pow(q, c.Int(3)), PropNegative) != True {
		t.Error("q^3 (q < 0) should be negative")
	}
	if c.Ask(c.Mul(p, q), PropNegative) != True {
		t.Error("p*q should be negative")
	}
	if c.Ask(c.Add(o, o), PropEven) != True {
		t.Error("odd + odd should be even")
	}
	if c.Ask(c.Add(e, o), PropOdd) != True {
		t.Error("even + odd should be odd")
	}
	if c.Ask(c.Mul(e, o), PropEven) != True {
		t.Error("even * odd should be even")
	}
	if c.Ask(c.Pow(p, r), PropPositive) != True {
		t.Error("positive^real should be positive")
	}
	if c.Ask(c.Call("exp", r), PropPositive) != True {
		t.Error("exp(real) should be positive")
	}
	if c.Ask(c.Call("cosh", r), PropPositive) != True {
		t.Error("cosh(real) should be positive")
	}
	if c.Ask(c.Call("sinh", q), PropNegative) != True {
		t.Error("sinh(negative) should be negative")
	}
	if c.Ask(c.Call("abs", q), PropPositive) != True {
		t.Error("abs(negative) should be positive")
	}
	if c.Ask(c.Call("log", p), PropReal) != True {
		t.Error("log(positive) should be real")
	}
	if c.Ask(c.Call("sqrt", q), PropReal) != False || c.Ask(c.Call("sqrt", q), PropComplex) != True {
		t.Error("sqrt(negative) should be complex and not real")
	}
	if c.Ask(c.Infinity(), PropFinite) != False || c.Ask(c.Infinity(), PropReal) != False {
		t.Error("oo must not be finite or real")
	}
}

func TestAssumptionsDoNotLeakBetweenContextsOrScopes(t *testing.T) {
	c1, c2 := New(), New()
	x1, err := c1.SymbolWith("x", Is(PropPositive), Is(PropInteger))
	if err != nil {
		t.Fatal(err)
	}
	x2 := c2.Symbol("x")
	if c2.Ask(x2, PropPositive) != Unknown || c2.Ask(x2, PropInteger) != Unknown {
		t.Fatal("assumptions leaked between contexts")
	}

	imported, err := c2.Import(x1)
	if err != nil {
		t.Fatal(err)
	}
	if c2.Ask(imported, PropPositive) != Unknown {
		t.Fatal("Import leaked assumptions into target context")
	}

	// Scope isolation.
	scope, err := c2.WithAssumptions(x2, Is(PropNegative))
	if err != nil {
		t.Fatal(err)
	}
	if scope.Ask(x2, PropNegative) != True {
		t.Fatal("scope did not see its own assumption")
	}
	if c2.Ask(x2, PropNegative) != Unknown {
		t.Fatal("scope leaked assumption back to context")
	}

	child := scope.Child()
	if err := child.Assume(x2, Is(PropInteger)); err != nil {
		t.Fatal(err)
	}
	if child.Ask(x2, PropNegative) != True || child.Ask(x2, PropInteger) != True {
		t.Fatal("child scope did not inherit parent assumptions")
	}
	if scope.Ask(x2, PropInteger) != Unknown {
		t.Fatal("child scope leaked assumption back to parent scope")
	}
}
