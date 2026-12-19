package gosym

import (
	"errors"
	"strings"
	"testing"
)

func TestTokenizeSpans(t *testing.T) {
	src := "  1.5e-2 * x**2 + sin(y, 3) "
	tokens, err := Tokenize(src)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		kind TokenKind
		text string
	}{
		{TokenNumber, "1.5e-2"},
		{TokenStar, "*"},
		{TokenIdent, "x"},
		{TokenCaret, "**"},
		{TokenNumber, "2"},
		{TokenPlus, "+"},
		{TokenIdent, "sin"},
		{TokenLParen, "("},
		{TokenIdent, "y"},
		{TokenComma, ","},
		{TokenNumber, "3"},
		{TokenRParen, ")"},
		{TokenEOF, ""},
	}
	if len(tokens) != len(want) {
		t.Fatalf("got %d tokens, want %d: %+v", len(tokens), len(want), tokens)
	}
	for i, w := range want {
		got := tokens[i]
		if got.Kind != w.kind || got.Text != w.text {
			t.Fatalf("token %d: got (%s, %q), want (%s, %q)", i, got.Kind, got.Text, w.kind, w.text)
		}
		if src[got.Span.Start:got.Span.End] != w.text {
			t.Fatalf("token %d span %+v slices %q, want %q", i, got.Span, src[got.Span.Start:got.Span.End], w.text)
		}
	}
}

func TestParseScientificDecimals(t *testing.T) {
	c := New()
	cases := [][2]string{
		{"1e0", "1"},
		{"1e3", "1000"},
		{"1E+3", "1000"},
		{"1e-3", "1/1000"},
		{"0.25e2", "25"},
		{".5e-1", "1/20"},
		{"-1.5e-2", "-3/200"},
		{"12.34E+2", "1234"},
	}
	for _, tc := range cases {
		got, err := c.Parse(tc[0])
		if err != nil {
			t.Fatalf("Parse(%q) failed: %v", tc[0], err)
		}
		want := c.MustParse(tc[1])
		if !got.Equal(want) {
			t.Fatalf("Parse(%q) = %s, want %s", tc[0], got, want)
		}
	}

	if _, err := c.Parse("1e1025"); !errors.Is(err, ErrBudgetExceeded) {
		t.Fatalf("expected ErrBudgetExceeded for 1e1025, got %v", err)
	}
	if _, err := c.Parse("1e999999999999999999999"); !errors.Is(err, ErrBudgetExceeded) {
		t.Fatalf("expected ErrBudgetExceeded for huge exponent, got %v", err)
	}
	for _, bad := range []string{"1e", "1e+", "1e-", "1E+x"} {
		if _, err := c.Parse(bad); !errors.Is(err, ErrMalformed) {
			t.Fatalf("expected ErrMalformed for %q, got %v", bad, err)
		}
	}
}

func TestParseImplicitMultiplicationMode(t *testing.T) {
	c := New()
	cases := [][2]string{
		{"2x", "2*x"},
		{"2x^2", "2*x^2"},
		{"-2x", "-2*x"},
		{"2(x+1)", "2*(x+1)"},
		{"(x+1)(x-1)", "(x+1)*(x-1)"},
		{"(x+1)x", "(x+1)*x"},
		{"(x+1)2", "(x+1)*2"},
		{"2sin(x)", "2*sin(x)"},
		{"2exp(x)", "2*exp(x)"},
		{"sin(x) cos(x)", "sin(x)*cos(x)"},
		{"x y", "x*y"},
		{"1/2x", "(1/2)*x"},
		{"1.5e-2x", "3/200*x"},
	}
	for _, tc := range cases {
		if _, err := c.Parse(tc[0]); !errors.Is(err, ErrMalformed) {
			t.Fatalf("explicit mode unexpectedly accepted %q (err=%v)", tc[0], err)
		}
		got, err := c.ParseWithOptions(tc[0], ParseOptions{ImplicitMul: true})
		if err != nil {
			t.Fatalf("implicit mode rejected %q: %v", tc[0], err)
		}
		want := c.MustParse(tc[1])
		if !got.Equal(want) {
			t.Fatalf("implicit Parse(%q) = %s, want %s", tc[0], got, want)
		}
	}

	// Adjacent numbers must never implicitly multiply.
	if _, err := c.ParseWithOptions("2 3", ParseOptions{ImplicitMul: true}); !errors.Is(err, ErrMalformed) {
		t.Fatalf("expected ErrMalformed for '2 3', got %v", err)
	}
}

func TestParseSafeLimitsAndErrorSpans(t *testing.T) {
	c := New()

	if _, err := c.ParseWithOptions("x+y", ParseOptions{MaxBytes: 2}); !errors.Is(err, ErrBudgetExceeded) {
		t.Fatalf("expected MaxBytes budget error, got %v", err)
	}
	if _, err := c.ParseWithOptions("x+y+z", ParseOptions{MaxTokens: 3}); !errors.Is(err, ErrBudgetExceeded) {
		t.Fatalf("expected MaxTokens budget error, got %v", err)
	}
	if _, err := c.ParseWithOptions("(((x)))", ParseOptions{MaxDepth: 2}); !errors.Is(err, ErrBudgetExceeded) {
		t.Fatalf("expected MaxDepth budget error, got %v", err)
	}
	if _, err := c.ParseWithOptions(strings.Repeat("9", 20), ParseOptions{MaxNumberDigits: 10}); !errors.Is(err, ErrBudgetExceeded) {
		t.Fatalf("expected MaxNumberDigits budget error, got %v", err)
	}
	if _, err := c.ParseWithOptions("1e20", ParseOptions{MaxExponent: 10}); !errors.Is(err, ErrBudgetExceeded) {
		t.Fatalf("expected MaxExponent budget error, got %v", err)
	}
	if _, err := c.ParseWithOptions("x", ParseOptions{MaxDepth: -1}); !errors.Is(err, ErrMalformed) {
		t.Fatalf("expected ErrMalformed for negative MaxDepth, got %v", err)
	}

	_, err := c.Parse("x + @")
	var detail *Error
	if !errors.As(err, &detail) || detail.Span != (Span{Start: 4, End: 5}) || detail.Offset != 4 {
		t.Fatalf("unexpected error span: %+v", detail)
	}
}

func TestCanonicalRoundTripAfterLargeExactPowerFold(t *testing.T) {
	c := New()
	e, err := c.Parse("7000000000^170")
	if err != nil {
		t.Fatal(err)
	}
	text := e.String()
	if len(text) <= MaxNumberDigits {
		t.Fatalf("regression fixture no longer exceeds the default digit limit: %d", len(text))
	}
	if _, err := c.Parse(text); !errors.Is(err, ErrBudgetExceeded) {
		t.Fatalf("default raw-input limit error = %v, want ErrBudgetExceeded", err)
	}
	roundTrip, err := c.ParseWithOptions(text, ParseOptions{MaxNumberDigits: len(text)})
	if err != nil {
		t.Fatalf("canonical parse with explicit digit allowance: %v", err)
	}
	if !roundTrip.Equal(e) {
		t.Fatalf("large folded power did not round-trip")
	}
}
