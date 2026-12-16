package gosym

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestDAGInterchangeDeterministicAndShared(t *testing.T) {
	c1 := New()
	for _, s := range []string{"z", "y", "x"} {
		c1.Symbol(s)
	}
	e1 := c1.MustParse("sin(x + y) + cos(y + x) + 2/3*z^2")

	c2 := New()
	for _, s := range []string{"x", "y", "z"} {
		c2.Symbol(s)
	}
	e2 := c2.MustParse("2/3*z^2 + cos(x + y) + sin(y + x)")

	b1, err := c1.MarshalDAG(e1)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := c2.MarshalDAG(e2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("non-deterministic DAG JSON:\n%s\nvs\n%s", b1, b2)
	}

	var doc dagDocument
	if err := json.Unmarshal(b1, &doc); err != nil {
		t.Fatal(err)
	}
	sumCount := 0
	for _, n := range doc.Nodes {
		if n.Kind == "sum" {
			sumCount++
		}
	}
	// Outer sum + shared inner (x + y) = 2 sum nodes total.
	if sumCount != 2 {
		t.Fatalf("expected shared inner sum to be emitted once, got %d sum nodes in %s", sumCount, b1)
	}

	fp1, err := c1.Fingerprint(e1)
	if err != nil {
		t.Fatal(err)
	}
	fp2, err := c2.Fingerprint(e2)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(fp1, "gosym-dag-v1:") || fp1 != fp2 {
		t.Fatalf("fingerprint mismatch: %q vs %q", fp1, fp2)
	}

	c3 := New()
	imported, err := c3.UnmarshalDAG(b1)
	if err != nil {
		t.Fatal(err)
	}
	if imported.String() != e1.String() {
		t.Fatalf("round-trip text mismatch: %q != %q", imported, e1)
	}
	fp3, err := c3.Fingerprint(imported)
	if err != nil || fp3 != fp1 {
		t.Fatalf("round-trip fingerprint mismatch: %q vs %q (%v)", fp3, fp1, err)
	}
}

func TestImportAcrossContexts(t *testing.T) {
	c1, c2 := New(), New()
	e1 := c1.MustParse("sin(x + y) + cos(x + y) + 3/4*x^(-2) + f(x, y)")

	same, err := c1.Import(e1)
	if err != nil || !same.Equal(e1) {
		t.Fatalf("same-context import failed: %v %v", same, err)
	}

	e2, err := c2.Import(e1)
	if err != nil {
		t.Fatal(err)
	}
	if e2.String() != e1.String() {
		t.Fatalf("imported text mismatch: %q != %q", e2, e1)
	}
	// Verify sharing was preserved in c2.
	if !e2.Equal(c2.MustParse("sin(x + y) + cos(x + y) + 3/4*x^(-2) + f(x, y)")) {
		t.Fatal("imported expression not canonically interned in target context")
	}

	if _, err := c2.Import(Expr{}); !errors.Is(err, ErrMalformed) {
		t.Fatalf("expected ErrMalformed for invalid expr, got %v", err)
	}
}

func TestUnmarshalDAGValidation(t *testing.T) {
	c := New()
	cases := []struct {
		name string
		data string
		want error
	}{
		{"empty", "", ErrMalformed},
		{"bad json", "{", ErrMalformed},
		{"trailing data", `{"format":"gosym-dag","version":1,"root":0,"nodes":[{"kind":"undefined"}]} {}`, ErrMalformed},
		{"unknown field", `{"format":"gosym-dag","version":1,"root":0,"extra":1,"nodes":[{"kind":"undefined"}]}`, ErrMalformed},
		{"wrong format", `{"format":"other","version":1,"root":0,"nodes":[{"kind":"undefined"}]}`, ErrMalformed},
		{"unsupported version", `{"format":"gosym-dag","version":2,"root":0,"nodes":[{"kind":"undefined"}]}`, ErrUnsupported},
		{"empty nodes", `{"format":"gosym-dag","version":1,"root":0,"nodes":[]}`, ErrMalformed},
		{"root out of range", `{"format":"gosym-dag","version":1,"root":1,"nodes":[{"kind":"undefined"}]}`, ErrMalformed},
		{"child out of range", `{"format":"gosym-dag","version":1,"root":0,"nodes":[{"kind":"function","name":"sin","args":[5]}]}`, ErrMalformed},
		{"self cycle", `{"format":"gosym-dag","version":1,"root":0,"nodes":[{"kind":"function","name":"f","args":[0]}]}`, ErrMalformed},
		{"two node cycle", `{"format":"gosym-dag","version":1,"root":0,"nodes":[{"kind":"function","name":"f","args":[1]},{"kind":"function","name":"g","args":[0]}]}`, ErrMalformed},
		{"zero denom", `{"format":"gosym-dag","version":1,"root":0,"nodes":[{"kind":"number","num":"1","den":"0"}]}`, ErrMalformed},
		{"negative denom", `{"format":"gosym-dag","version":1,"root":0,"nodes":[{"kind":"number","num":"1","den":"-2"}]}`, ErrMalformed},
		{"bad num", `{"format":"gosym-dag","version":1,"root":0,"nodes":[{"kind":"number","num":"abc","den":"1"}]}`, ErrMalformed},
		{"bad symbol", `{"format":"gosym-dag","version":1,"root":0,"nodes":[{"kind":"symbol","name":"1bad"}]}`, ErrMalformed},
		{"reserved symbol", `{"format":"gosym-dag","version":1,"root":0,"nodes":[{"kind":"symbol","name":"undefined"}]}`, ErrMalformed},
		{"power wrong arity", `{"format":"gosym-dag","version":1,"root":1,"nodes":[{"kind":"symbol","name":"x"},{"kind":"power","args":[0]}]}`, ErrMalformed},
		{"empty sum", `{"format":"gosym-dag","version":1,"root":0,"nodes":[{"kind":"sum"}]}`, ErrMalformed},
		{"unknown kind", `{"format":"gosym-dag","version":1,"root":0,"nodes":[{"kind":"matrix"}]}`, ErrMalformed},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := c.UnmarshalDAG([]byte(tc.data)); !errors.Is(err, tc.want) {
				t.Fatalf("UnmarshalDAG(%s) = %v, want %v", tc.data, err, tc.want)
			}
		})
	}
}

func TestUnmarshalDAGCanonicalizesInput(t *testing.T) {
	c := New()
	// Non-canonical sum: x + x + 0
	raw := `{"format":"gosym-dag","version":1,"root":2,"nodes":[{"kind":"symbol","name":"x"},{"kind":"number","num":"0","den":"1"},{"kind":"sum","args":[0,0,1]}]}`
	e, err := c.UnmarshalDAG([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if !e.Equal(c.MustParse("2*x")) {
		t.Fatalf("got %s, want 2*x", e)
	}
}

func FuzzUnmarshalDAG(f *testing.F) {
	c := New()
	seed, _ := c.MarshalDAG(c.MustParse("sin(x^2) + 3/4*y"))
	f.Add(seed)
	f.Add([]byte(`{"format":"gosym-dag","version":1,"root":0,"nodes":[{"kind":"symbol","name":"x"}]}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		ctx := New()
		e, err := ctx.UnmarshalDAG(data)
		if err != nil {
			return
		}
		out, err := ctx.MarshalDAG(e)
		if err != nil {
			t.Fatalf("MarshalDAG after valid UnmarshalDAG failed: %v", err)
		}
		ctx2 := New()
		e2, err := ctx2.UnmarshalDAG(out)
		if err != nil {
			t.Fatalf("second UnmarshalDAG failed: %v", err)
		}
		if e2.String() != e.String() {
			t.Fatalf("mismatch after re-marshal: %q != %q", e2, e)
		}
	})
}
