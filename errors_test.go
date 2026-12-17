package gosym

import (
	"errors"
	"testing"
)

func TestErrorCategories(t *testing.T) {
	c := New()
	x := c.Symbol("x")
	tests := []struct {
		name string
		want error
		call func() error
	}{
		{
			name: "unsupported",
			want: ErrUnsupported,
			call: func() error {
				_, err := c.Diff(c.MustParse("f(x)"), x)
				return err
			},
		},
		{
			name: "undefined",
			want: ErrUndefined,
			call: func() error {
				_, err := c.EvalFloat(c.Undefined(), nil)
				return err
			},
		},
		{
			name: "budget exceeded",
			want: ErrBudgetExceeded,
			call: func() error {
				_, err := c.Expand(c.MustParse("(x+1)^20"), 2)
				return err
			},
		},
		{
			name: "malformed",
			want: ErrMalformed,
			call: func() error {
				_, err := c.Parse("1+")
				return err
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.call()
			if !errors.Is(err, tc.want) {
				t.Fatalf("errors.Is(%v, %v) = false", err, tc.want)
			}
			var detail *Error
			if !errors.As(err, &detail) {
				t.Fatalf("errors.As(%T) = false", err)
			}
			if detail.Kind.String() != tc.want.Error() || detail.Op == "" || detail.Message == "" {
				t.Fatalf("incomplete error detail: %+v", detail)
			}
		})
	}
}

func TestParseErrorReportsByteOffset(t *testing.T) {
	_, err := New().Parse("x + @")
	var detail *Error
	if !errors.As(err, &detail) || !errors.Is(err, ErrMalformed) {
		t.Fatalf("unexpected error: %v", err)
	}
	if !detail.HasOffset || detail.Offset != 4 || detail.Op != "parse" {
		t.Fatalf("unexpected parse detail: %+v", detail)
	}
}

func TestContextMismatchPanicIsTyped(t *testing.T) {
	c1, c2 := New(), New()
	deferredPanic := func() (recovered any) {
		defer func() { recovered = recover() }()
		c1.Add(c1.Symbol("x"), c2.Symbol("y"))
		return nil
	}()
	err, ok := deferredPanic.(error)
	if !ok || !errors.Is(err, ErrContextMismatch) {
		t.Fatalf("unexpected panic: %#v", deferredPanic)
	}
	var detail *Error
	if !errors.As(err, &detail) || detail.Kind != ErrorContextMismatch {
		t.Fatalf("missing context detail: %#v", deferredPanic)
	}
}

func TestPolynomialLimitIsBudgetError(t *testing.T) {
	c := New()
	x := c.Symbol("x")
	_, err := c.AsPolynomial(c.MustParse("x^257"), x)
	if !errors.Is(err, ErrBudgetExceeded) {
		t.Fatalf("expected budget error, got %v", err)
	}
}

func TestErrorKindMatchingDoesNotCrossCategories(t *testing.T) {
	err := newError(ErrorUnsupported, "test", "fixture")
	if errors.Is(err, ErrUndefined) || errors.Is(err, ErrMalformed) {
		t.Fatal("error matched an unrelated category")
	}
	if !errors.Is(err, &Error{Kind: ErrorUnsupported}) {
		t.Fatal("typed Error target did not match its kind")
	}
}
