package gosym

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestContextCancellationAcrossOperations(t *testing.T) {
	c := New()
	x := c.Symbol("x")
	e := c.MustParse("(x + 1)^4 + sin(x^2)")
	p, err := c.AsPolynomial(c.MustParse("(x+1)^4"), x)
	if err != nil {
		t.Fatal(err)
	}
	q, err := c.AsPolynomial(c.MustParse("x+1"), x)
	if err != nil {
		t.Fatal(err)
	}
	dagBytes, err := c.MarshalDAG(e)
	if err != nil {
		t.Fatal(err)
	}
	c2 := New()

	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()

	ops := []struct {
		name string
		call func() error
	}{
		{"DiffContext", func() error { _, err := c.DiffContext(canceledCtx, e, x, Budget{}); return err }},
		{"SubstituteContext", func() error {
			_, err := c.SubstituteContext(canceledCtx, e, map[Expr]Expr{x: c.Int(2)}, Budget{})
			return err
		}},
		{"EvalExactContext", func() error {
			_, err := c.EvalExactContext(canceledCtx, c.MustParse("x+1"), map[Expr]Expr{x: c.Int(2)}, Budget{})
			return err
		}},
		{"EvalFloatContext", func() error {
			_, err := c.EvalFloatContext(canceledCtx, e, map[string]float64{"x": 1}, Budget{})
			return err
		}},
		{"ExpandContext", func() error { _, err := c.ExpandContext(canceledCtx, c.MustParse("(x+1)^5"), Budget{}); return err }},
		{"AsPolynomialContext", func() error {
			_, err := c.AsPolynomialContext(canceledCtx, c.MustParse("(x+1)^4"), x, Budget{})
			return err
		}},
		{"ParseContext", func() error { _, err := c.ParseContext(canceledCtx, "x + 1", ParseOptions{}, Budget{}); return err }},
		{"DivRemContext", func() error { _, _, err := p.DivRemContext(canceledCtx, q, Budget{}); return err }},
		{"GCDContext", func() error { _, err := p.GCDContext(canceledCtx, q, Budget{}); return err }},
		{"MarshalDAGContext", func() error { _, err := c.MarshalDAGContext(canceledCtx, e, Budget{}); return err }},
		{"UnmarshalDAGContext", func() error { _, err := c2.UnmarshalDAGContext(canceledCtx, dagBytes, Budget{}); return err }},
		{"ImportContext", func() error { _, err := c2.ImportContext(canceledCtx, e, Budget{}); return err }},
	}

	for _, op := range ops {
		t.Run(op.name, func(t *testing.T) {
			err := op.call()
			if !errors.Is(err, ErrCanceled) {
				t.Fatalf("expected ErrCanceled, got %v", err)
			}
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("expected wrapped context.Canceled, got %v", err)
			}
		})
	}
}

func TestBudgetLimits(t *testing.T) {
	c := New()
	x := c.Symbol("x")

	t.Run("deadline via context", func(t *testing.T) {
		ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
		defer cancel()
		_, err := c.DiffContext(ctx, c.MustParse("x^3"), x, Budget{})
		if !errors.Is(err, ErrBudgetExceeded) || !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected deadline budget error, got %v", err)
		}
	})

	t.Run("deadline via Budget.Deadline", func(t *testing.T) {
		_, err := c.ExpandContext(context.Background(), c.MustParse("(x+1)^3"), Budget{
			Deadline: time.Now().Add(-time.Second),
		})
		if !errors.Is(err, ErrBudgetExceeded) || !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected deadline budget error, got %v", err)
		}
	})

	t.Run("MaxDepth", func(t *testing.T) {
		nested := c.MustParse("sin(cos(exp(x)))")
		if _, err := c.DiffContext(context.Background(), nested, x, Budget{MaxDepth: 2}); !errors.Is(err, ErrBudgetExceeded) {
			t.Fatalf("expected MaxDepth budget error, got %v", err)
		}
		if _, err := c.DiffContext(context.Background(), nested, x, Budget{MaxDepth: 10}); err != nil {
			t.Fatalf("unexpected error with sufficient depth: %v", err)
		}
	})

	t.Run("MaxNodes", func(t *testing.T) {
		e := c.MustParse("(x + y + z)^3")
		if _, err := c.ExpandContext(context.Background(), e, Budget{MaxNodes: 2}); !errors.Is(err, ErrBudgetExceeded) {
			t.Fatalf("expected MaxNodes budget error, got %v", err)
		}
		if _, err := c.ExpandContext(context.Background(), e, Budget{MaxNodes: 500}); err != nil {
			t.Fatalf("unexpected error with sufficient nodes: %v", err)
		}
	})

	t.Run("MaxBits", func(t *testing.T) {
		bigExpr := c.MustParse("(2*x + 3)^16")
		if _, err := c.AsPolynomialContext(context.Background(), bigExpr, x, Budget{MaxBits: 8}); !errors.Is(err, ErrBudgetExceeded) {
			t.Fatalf("expected MaxBits budget error, got %v", err)
		}
		if _, err := c.AsPolynomialContext(context.Background(), bigExpr, x, Budget{MaxBits: 64}); err != nil {
			t.Fatalf("unexpected error with sufficient bits: %v", err)
		}
	})

	t.Run("MaxWork", func(t *testing.T) {
		p, _ := c.AsPolynomial(c.MustParse("x^6 - 1"), x)
		q, _ := c.AsPolynomial(c.MustParse("x^4 - 1"), x)
		if _, err := p.GCDContext(context.Background(), q, Budget{MaxWork: 2}); !errors.Is(err, ErrBudgetExceeded) {
			t.Fatalf("expected MaxWork budget error, got %v", err)
		}
		g, err := p.GCDContext(context.Background(), q, Budget{MaxWork: 200})
		if err != nil || !g.Expr(c, x).Equal(c.MustParse("x^2 - 1")) {
			t.Fatalf("unexpected GCD result: %v %v", g, err)
		}
	})

	t.Run("negative budget rejected", func(t *testing.T) {
		for _, b := range []Budget{
			{MaxNodes: -1},
			{MaxDepth: -1},
			{MaxBits: -1},
			{MaxWork: -1},
			{Timeout: -time.Second},
		} {
			if _, err := c.DiffContext(context.Background(), x, x, b); !errors.Is(err, ErrMalformed) {
				t.Fatalf("expected ErrMalformed for %+v, got %v", b, err)
			}
		}
	})
}
