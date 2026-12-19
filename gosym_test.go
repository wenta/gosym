package gosym

import (
	"math"
	"math/big"
	"math/rand"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"unsafe"
)

func TestCanonical(t *testing.T) {
	c := New()
	cases := [][2]string{{"2*x+3*x", "5*x"}, {"x+y+y+x", "2*x+2*y"}, {"2/3+1/6", "5/6"}, {"0.125+0.375", "1/2"}, {"1e3", "1000"}, {"1.5e-2", "3/200"}, {"-2^2", "-4"}, {"2^3^2", "512"}, {"2**3", "8"}, {"x*x*x^2", "x^4"}, {"(2/3)^-2", "9/4"}, {"sin(0)+cos(0)+log(1)", "1"}, {"x-x", "0"}, {"0^0", "1"}, {"1/0", "undefined"}, {"0*(1/0)", "undefined"}, {"08+010", "18"}, {"x/x", "x*x^(-1)"}}
	for _, p := range cases {
		a, b := c.MustParse(p[0]), c.MustParse(p[1])
		if !a.Equal(b) {
			t.Errorf("%s got %s want %s", p[0], a, b)
		}
	}
}
func TestParseErrors(t *testing.T) {
	c := New()
	for _, s := range []string{"", "1+", "(x", "x)", "1..2", "a @ b", "f(,)", "2x", "x^", "x\x00", "1e", "1e+", "1e-", "1e10000"} {
		if _, err := c.Parse(s); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
}
func TestImmutabilityAndSharing(t *testing.T) {
	c := New()
	n := big.NewRat(2, 3)
	e := c.Rat(n)
	n.SetInt64(8)
	r, _ := e.Rational()
	r.SetInt64(9)
	if e.String() != "2/3" {
		t.Fatal(e)
	}
	a := c.MustParse("sin(x+y)+cos(y+x)")
	args := a.Args()
	if !args[0].Args()[0].Equal(args[1].Args()[0]) {
		t.Fatal("not shared")
	}
	args[0] = c.Int(99)
	if a.Args()[0].Equal(args[0]) {
		t.Fatal("mutable args")
	}
	if !c.MustParse("y+x").Equal(c.MustParse("x+y")) {
		t.Fatal("order")
	}
}
func TestDiff(t *testing.T) {
	c := New()
	x := c.Symbol("x")
	for _, p := range [][2]string{{"x^3+sin(x^2)", "3*x^2+2*x*cos(x^2)"}, {"exp(x)*cos(x)", "exp(x)*cos(x)-exp(x)*sin(x)"}, {"log(x)", "x^-1"}, {"1/x", "-1*x^-2"}, {"sqrt(x)", "1/2*x^(-1/2)"}, {"sin(y)", "0"}, {"sinh(x)", "cosh(x)"}} {
		d, err := c.Diff(c.MustParse(p[0]), x)
		if err != nil || !d.Equal(c.MustParse(p[1])) {
			t.Errorf("diff %s got %s %v", p[0], d, err)
		}
	}
	for _, s := range []string{"f(x)", "undefined", "abs(x)"} {
		if _, err := c.Diff(c.MustParse(s), x); err == nil {
			t.Errorf("unsupported %s", s)
		}
	}
}
func TestSubstitute(t *testing.T) {
	c := New()
	x, y := c.Symbol("x"), c.Symbol("y")
	e := c.MustParse("x+2*y")
	if r := c.Substitute(e, map[Expr]Expr{x: y, y: x}); !r.Equal(c.MustParse("y+2*x")) {
		t.Fatal(r)
	}
	r, err := c.EvalExact(e, map[Expr]Expr{x: c.MustParse("1/3"), y: c.MustParse("2/3")})
	if err != nil || r.RatString() != "5/3" {
		t.Fatal(r, err)
	}
	s := c.FreeSymbols(c.MustParse("f(z,x,z,y)"))
	if len(s) != 3 || s[0].Name() != "x" || s[2].Name() != "z" {
		t.Fatal(s)
	}
}
func TestExpand(t *testing.T) {
	c := New()
	for _, p := range [][2]string{{"(x+1)^3", "x^3+3*x^2+3*x+1"}, {"(x+y)*(x-y)", "x^2-y^2"}, {"(x+1)*(y+2)", "x*y+2*x+y+2"}} {
		r, err := c.Expand(c.MustParse(p[0]), 1000)
		if err != nil || !r.Equal(c.MustParse(p[1])) {
			t.Errorf("expand %s got %s %v", p[0], r, err)
		}
	}
	if _, err := c.Expand(c.MustParse("(x+y)^100"), 10); err == nil {
		t.Fatal("budget")
	}
}
func TestPolynomial(t *testing.T) {
	c := New()
	x := c.Symbol("x")
	p, err := c.AsPolynomial(c.MustParse("(x+1)^3"), x)
	if err != nil || p.Degree() != 3 || p.Coeff(2).RatString() != "3" {
		t.Fatal(p, err)
	}
	q, _ := c.AsPolynomial(c.MustParse("x+1"), x)
	d, r, err := p.DivRem(q)
	if err != nil || r.Degree() != -1 || !d.Expr(c, x).Equal(c.MustParse("x^2+2*x+1")) {
		t.Fatal(d, r, err)
	}
	g := p.GCD(q)
	if !g.Expr(c, x).Equal(q.Expr(c, x)) {
		t.Fatal(g)
	}
	if _, err = c.AsPolynomial(c.MustParse("x^257"), x); err == nil {
		t.Fatal("degree limit")
	}
	if _, err = c.AsPolynomial(c.MustParse("y*x"), x); err == nil {
		t.Fatal("non-rational coefficient")
	}
	for _, tc := range []struct {
		s     string
		roots []string
	}{{"x^2-4", []string{"-2", "2"}}, {"(2*x-1)^2", []string{"1/2"}}, {"x^2-2", nil}, {"x^2+1", nil}, {"3*x-1", []string{"1/3"}}, {"1", nil}} {
		p, err := c.AsPolynomial(c.MustParse(tc.s), x)
		if err != nil {
			t.Fatal(err)
		}
		rs, err := p.RationalRootsLowDegree()
		if err != nil || len(rs) != len(tc.roots) {
			t.Fatal(tc.s, rs, err)
		}
		for i, r := range rs {
			if r.RatString() != tc.roots[i] {
				t.Fatal(tc.s, r)
			}
		}
	}
}
func TestFloat(t *testing.T) {
	c := New()
	r, err := c.EvalFloat(c.MustParse("sin(x)^2+cos(x)^2"), map[string]float64{"x": 1.2})
	if err != nil || math.Abs(r-1) > 1e-14 {
		t.Fatal(r, err)
	}
	for _, s := range []string{"sqrt(-1)", "log(-1)", "x", "f(2)", "undefined"} {
		if _, err := c.EvalFloat(c.MustParse(s), nil); err == nil {
			t.Fatal(s)
		}
	}
}
func TestConcurrent(t *testing.T) {
	c := New()
	want := c.MustParse("sin(x+y)+2*x")
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				if !want.Equal(c.MustParse("2*x+sin(y+x)")) {
					t.Error("interning mismatch")
				}
			}
		}()
	}
	wg.Wait()
}
func TestGeneratedPolynomialIdentities(t *testing.T) {
	r := rand.New(rand.NewSource(42))
	c := New()
	x := c.Symbol("x")
	for i := 0; i < 1000; i++ {
		a, b, k := int64(r.Intn(19)-9), int64(r.Intn(19)-9), int64(r.Intn(19)-9)
		u := c.Add(x, c.Int(a))
		v := c.Add(x, c.Int(b))
		e := c.Mul(u, v)
		p, err := c.AsPolynomial(e, x)
		if err != nil {
			t.Fatal(err)
		}
		d, err := c.Diff(e, x)
		if err != nil {
			t.Fatal(err)
		}
		for _, pair := range []struct {
			e    Expr
			want int64
		}{{p.Expr(c, x), (k + a) * (k + b)}, {d, 2*k + a + b}} {
			n, err := c.EvalExact(pair.e, map[Expr]Expr{x: c.Int(k)})
			if err != nil || n.Cmp(big.NewRat(pair.want, 1)) != 0 {
				t.Fatal(i, pair.e, n, err)
			}
		}
		q, _ := c.AsPolynomial(u, x)
		quot, rem, err := p.DivRem(q)
		if err != nil || rem.Degree() != -1 || !quot.Expr(c, x).Equal(v) {
			t.Fatal(i, quot, rem, err)
		}
	}
}
func FuzzParseRoundtrip(f *testing.F) {
	for _, s := range []string{"x+1", "-2^2", "(x+y)^2", "2/3*x", "f(x,y)", "x^(-1/2)", "(x^y)^z", "7000000000^170"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		c := New()
		e, err := c.Parse(s)
		if err != nil {
			return
		}
		text := e.String()
		if len(text) > MaxInputBytes {
			return
		}
		// Exact folding may turn a short power into an integer containing more
		// than the default raw-input digit limit. The canonical output remains
		// bounded by MaxInputBytes here, so raise only the digit allowance needed
		// to verify the printer/parser round-trip.
		v, err := c.ParseWithOptions(text, ParseOptions{MaxNumberDigits: len(text)})
		if err != nil || !v.Equal(e) {
			t.Fatalf("%q -> %s -> %s: %v", s, e, v, err)
		}
	})
}
func BenchmarkParse(b *testing.B) {
	for i := 0; i < b.N; i++ {
		c := New()
		c.MustParse("sin(x^2+1)+cos(x^2+1)+3*x^4")
	}
}
func BenchmarkDiffWarm(b *testing.B) {
	c := New()
	x := c.Symbol("x")
	e := c.MustParse("sin(x^2+1)+cos(x^2+1)+3*x^4")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = c.Diff(e, x)
	}
}
func BenchmarkPolynomial(b *testing.B) {
	c := New()
	x := c.Symbol("x")
	e := c.MustParse("(x+1)^32")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = c.AsPolynomial(e, x)
	}
}

func BenchmarkInternHit(b *testing.B) {
	c := New()
	x := c.Symbol("x")
	c.Call("f", x)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c.Call("f", x)
	}
	b.ReportMetric(float64(unsafe.Sizeof(node{})), "node-bytes")
}

func BenchmarkInternMissBatch(b *testing.B) {
	const batch = 256
	names := make([]string, batch)
	for i := range names {
		names[i] = "symbol_" + strconv.Itoa(i)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c := New()
		for _, name := range names {
			c.Symbol(name)
		}
	}
	b.ReportMetric(float64(unsafe.Sizeof(node{})), "node-bytes")
	b.ReportMetric(batch, "nodes/op")
}

func BenchmarkInternHitParallel(b *testing.B) {
	c := New()
	x := c.Symbol("x")
	c.Call("f", x)
	b.ReportAllocs()
	b.SetParallelism(1)
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			c.Call("f", x)
		}
	})
}

func BenchmarkInternDistinctParallel(b *testing.B) {
	const distinct = 256
	c := New()
	args := make([]Expr, distinct)
	for i := range args {
		args[i] = c.Symbol("x_" + strconv.Itoa(i))
		c.Call("f", args[i])
	}
	var goroutineID atomic.Uint64
	b.ReportAllocs()
	b.SetParallelism(1)
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		i := int(goroutineID.Add(1))
		for pb.Next() {
			c.Call("f", args[i&(distinct-1)])
			i++
		}
	})
}
