package main

import "testing"

func TestCLI(t *testing.T) {
	for _, args := range [][]string{{"version"}, {"simplify", "2*x+3*x"}, {"diff", "x^2", "x"}, {"expand", "(x+1)^2"}, {"poly", "(x+1)^2", "x"}, {"gcd", "x^2-1", "x-1", "x"}, {"roots-q", "x^2-4", "x"}, {"substitute", "x^2", "x", "2"}, {"eval", "x+1", "x=2"}} {
		if err := run(args); err != nil {
			t.Errorf("%v: %v", args, err)
		}
	}
	for _, args := range [][]string{{"diff", "x^2"}, {"diff", "x^x", "x"}, {"expand", "(x+1)^10", "1"}, {"roots-q", "0", "x"}, {"eval", "x"}, {"simplify", "1/0"}, {"unknown", "x"}, {"poly", "sin(x)", "x"}, {"simplify", "x+"}} {
		if err := run(args); err == nil {
			t.Errorf("expected error: %v", args)
		}
	}
}
