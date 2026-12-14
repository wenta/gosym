package main

import (
	"fmt"
	"gosym.dev/gosym"
	"os"
	"strconv"
	"strings"
)

func run(args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" {
		fmt.Println("GoSym", gosym.Version, "\n  simplify EXPR\n  diff EXPR VAR\n  expand EXPR [BUDGET]\n  substitute EXPR VAR VALUE\n  eval EXPR VAR=VALUE ...\n  poly EXPR VAR\n  gcd EXPR EXPR VAR\n  roots-q EXPR VAR\n  version")
		return nil
	}
	if args[0] == "version" {
		fmt.Println(gosym.Version)
		return nil
	}
	if len(args) < 2 {
		return fmt.Errorf("expression required (see help)")
	}
	c := gosym.New()
	e, err := c.Parse(args[1])
	if err != nil {
		return err
	}
	varSymbol := func(s string) (gosym.Expr, error) {
		v, err := c.Parse(s)
		if err != nil {
			return v, err
		}
		if v.Kind() != gosym.Symbol || v.Name() != s {
			return v, fmt.Errorf("expected variable name")
		}
		return v, nil
	}
	var r gosym.Expr
	switch args[0] {
	case "simplify":
		if len(args) != 2 {
			return fmt.Errorf("expected one expression")
		}
		r = e
	case "diff", "poly", "roots-q":
		if len(args) != 3 {
			return fmt.Errorf("expected expression and variable")
		}
		x, er := varSymbol(args[2])
		if er != nil {
			return er
		}
		if args[0] == "diff" {
			r, err = c.Diff(e, x)
		} else {
			p, er := c.AsPolynomial(e, x)
			if er != nil {
				return er
			}
			if args[0] == "poly" {
				r = p.Expr(c, x)
			} else {
				roots, er := p.RationalRootsLowDegree()
				if er != nil {
					return er
				}
				s := []string{}
				for _, v := range roots {
					s = append(s, v.RatString())
				}
				fmt.Println("{" + strings.Join(s, ", ") + "}")
				return nil
			}
		}
	case "expand":
		budget := 10000
		if len(args) > 3 {
			return fmt.Errorf("too many arguments")
		}
		if len(args) == 3 {
			budget, err = strconv.Atoi(args[2])
			if err != nil {
				return err
			}
		}
		r, err = c.Expand(e, budget)
	case "substitute":
		if len(args) != 4 {
			return fmt.Errorf("expected expression, variable, value")
		}
		x, er := varSymbol(args[2])
		if er != nil {
			return er
		}
		v, er := c.Parse(args[3])
		if er != nil {
			return er
		}
		r = c.Substitute(e, map[gosym.Expr]gosym.Expr{x: v})
	case "eval":
		values := map[string]float64{}
		for _, s := range args[2:] {
			k, v, ok := strings.Cut(s, "=")
			if !ok {
				return fmt.Errorf("expected VAR=VALUE")
			}
			n, er := strconv.ParseFloat(v, 64)
			if er != nil {
				return er
			}
			values[k] = n
		}
		n, er := c.EvalFloat(e, values)
		if er != nil {
			return er
		}
		fmt.Println(n)
		return nil
	case "gcd":
		if len(args) != 4 {
			return fmt.Errorf("expected two expressions and variable")
		}
		f, er := c.Parse(args[2])
		if er != nil {
			return er
		}
		x, er := varSymbol(args[3])
		if er != nil {
			return er
		}
		p, er := c.AsPolynomial(e, x)
		if er != nil {
			return er
		}
		q, er := c.AsPolynomial(f, x)
		if er != nil {
			return er
		}
		r = p.GCD(q).Expr(c, x)
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
	if err != nil {
		return err
	}
	if r.Kind() == gosym.Undefined {
		return fmt.Errorf("undefined result")
	}
	fmt.Println(r)
	return nil
}
func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "gosym:", err)
		os.Exit(1)
	}
}
