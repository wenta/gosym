package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestCLI(t *testing.T) {
	for _, args := range [][]string{
		{"version"},
		{"simplify", "2*x+3*x"},
		{"cancel", "(x^2-1)/(x-1)"},
		{"collect", "a*x+b*x+1", "x"},
		{"diff", "x^2", "x"},
		{"diff", "x^x", "x"},
		{"integrate", "3*x^2+cos(x)", "x"},
		{"grad", "x^2*y+y^2", "x,y"},
		{"expand", "(x+1)^2"},
		{"poly", "(x+1)^2", "x"},
		{"gcd", "x^2-1", "x-1", "x"},
		{"roots-q", "x^2-4", "x"},
		{"substitute", "x^2", "x", "2"},
		{"eval", "x+1", "x=2"},
		{"pretty", "x^2+pi"},
		{"latex", "x^2+pi"},
	} {
		var out bytes.Buffer
		if err := runIO(args, strings.NewReader(""), &out); err != nil {
			t.Errorf("%v: %v", args, err)
		}
	}
	for _, args := range [][]string{
		{"diff", "x^2"},
		{"diff", "f(x)", "x"},
		{"integrate", "exp(x^2)", "x"},
		{"expand", "(x+1)^10", "1"},
		{"roots-q", "0", "x"},
		{"eval", "x"},
		{"simplify", "1/0"},
		{"unknown", "x"},
		{"poly", "sin(x)", "x"},
		{"simplify", "x+"},
	} {
		var out bytes.Buffer
		if err := runIO(args, strings.NewReader(""), &out); err == nil {
			t.Errorf("expected error: %v", args)
		}
	}
}

func TestCLIJSONAndREPL(t *testing.T) {
	var out bytes.Buffer
	if err := runIO([]string{"--json", "integrate", "1/x", "x"}, strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	var resp cliResponse
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatalf("invalid JSON %q: %v", out.String(), err)
	}
	if !resp.OK || resp.Result != "log(x)" || resp.LaTeX != `\ln\left(x\right)` || len(resp.Conditions) != 1 || !strings.HasPrefix(resp.Fingerprint, "gosym-dag-v1:") {
		t.Fatalf("unexpected JSON response: %+v", resp)
	}

	out.Reset()
	if err := runIO([]string{"--json", "integrate", "exp(x^2)", "x"}, strings.NewReader(""), &out); err == nil {
		t.Fatal("expected error for unsupported integral")
	}
	var errResp cliResponse
	if err := json.Unmarshal(out.Bytes(), &errResp); err != nil {
		t.Fatalf("invalid error JSON %q: %v", out.String(), err)
	}
	if errResp.OK || errResp.ErrorKind != "unsupported" {
		t.Fatalf("unexpected error JSON response: %+v", errResp)
	}

	out.Reset()
	replIn := strings.NewReader(":help\nx + x\n:pretty x^2 + pi\n:latex x^2\n:diff x x^3\n:integrate x 2*x\n:quit\n")
	if err := runIO([]string{"repl"}, replIn, &out); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{"2*x", "x²", `x^{2}`, "3*x^2"} {
		if !strings.Contains(got, want) {
			t.Fatalf("REPL output missing %q:\n%s", want, got)
		}
	}
}
