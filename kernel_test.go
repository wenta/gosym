package gosym

import "testing"

func TestStructuralOrderingIndependentOfConstructionOrder(t *testing.T) {
	inputs := []string{
		"z + f(x+y) + x^2 + a + g(y,x)",
		"a + g(y,x) + x^2 + f(y+x) + z",
	}

	c1 := New()
	for _, name := range []string{"z", "y", "x", "a"} {
		c1.Symbol(name)
	}
	e1 := c1.MustParse(inputs[0])

	c2 := New()
	for _, name := range []string{"a", "x", "y", "z"} {
		c2.Symbol(name)
	}
	e2 := c2.MustParse(inputs[1])

	if e1.String() != e2.String() {
		t.Fatalf("construction order changed canonical text: %q != %q", e1, e2)
	}
	if e1.n.hash != e2.n.hash {
		t.Fatalf("construction order changed structural hash: %x != %x", e1.n.hash, e2.n.hash)
	}
}

func TestInterningUsesStructureAndFormatsLazily(t *testing.T) {
	c := New()
	x, y := c.Symbol("x"), c.Symbol("y")
	e := c.Add(c.Pow(x, c.Int(2)), c.Call("f", y))
	if e.n.text != "" {
		t.Fatalf("expression formatted eagerly: %q", e.n.text)
	}
	if got := c.Add(c.Call("f", y), c.Pow(x, c.Int(2))); !got.Equal(e) {
		t.Fatal("structurally identical expression was not interned")
	}
	if got := e.String(); got == "" || e.n.text != got {
		t.Fatalf("lazy formatting did not cache text: %q", got)
	}
}

func TestStructuralHashDistinguishesNodePayloads(t *testing.T) {
	c := New()
	nodes := []Expr{
		c.Int(1),
		c.Int(-1),
		c.Symbol("x"),
		c.Symbol("y"),
		c.Call("f", c.Symbol("x")),
		c.Call("g", c.Symbol("x")),
		c.Call("f", c.Symbol("y")),
	}
	seen := make(map[uint64]Expr, len(nodes))
	for _, e := range nodes {
		if other, ok := seen[e.n.hash]; ok {
			t.Fatalf("unexpected hash collision between %s and %s", other, e)
		}
		seen[e.n.hash] = e
	}
}

func TestInterningVerifiesHashCollisions(t *testing.T) {
	c := New()
	x, y := c.Symbol("x"), c.Symbol("y")

	// Force equal child hashes to exercise the collision bucket independently
	// of the hash function's normal distribution.
	y.n.hash = x.n.hash
	fx, fy := c.Call("f", x), c.Call("f", y)
	if fx.n.hash != fy.n.hash {
		t.Fatal("test did not create a hash collision")
	}
	if fx.Equal(fy) {
		t.Fatal("hash collision equated distinct structures")
	}
	if got := c.Call("f", x); !got.Equal(fx) {
		t.Fatal("collision bucket did not preserve exact interning")
	}
}
